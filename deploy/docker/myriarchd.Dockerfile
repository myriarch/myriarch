# syntax=docker/dockerfile:1.7
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# myriarchd - multi-stage build: web UI (Node 24 + pnpm) -> Go binary with embedded UI -> distroless.
#
# The build context is the repository root:
#   docker build -f deploy/docker/myriarchd.Dockerfile \
#       --build-arg VERSION=1.0.0 --build-arg COMMIT=$(git rev-parse --short HEAD) \
#       -t registry.example.com/myriarch/myriarch:1.0.0 .
# Running it on Kubernetes: deploy/helm/myriarch (image path in values.yaml).
# The image holds LICENSE and THIRD_PARTY_NOTICES in /usr/share/licenses/myriarch/ (both are in the repository root, which is
# the build context); myriarchd serves the same texts under /licenses.
# Data directory contract (the same as the published image, deploy/README.md "Published images"): /var/lib/myriarchd exists, is
# empty and belongs to 65532:65532, the user of the image, so that a named volume (Docker copies owner and mode of the directory
# into an empty volume) or a PVC mounted there is writable for the non-root user. deploy/compose/production/compose.yaml mounts
# a named volume there.

# ---- 1. Web UI -> internal/webui/dist -------------------------------------------------
# The Node.js major is the one of .node-version (ci/check.sh verifies it); Node 24 still bundles corepack, which provides pnpm.
FROM node:24-bookworm-slim@sha256:d6aa754f16b3197301076f047b5def2f02ea1dbbc2ca920407d46d7ec7f87b20 AS web
ENV CI=true
RUN corepack enable
WORKDIR /src/web
# Dependencies first (layer cache); the pnpm version comes from package.json (packageManager)
COPY web/package.json web/pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY web/ ./
COPY api/openapi.yaml /src/api/openapi.yaml
# vite.config.ts writes to ../internal/webui/dist
RUN mkdir -p /src/internal/webui && pnpm build

# ---- 2. Go binary (-tags embedui) -------------------------------------------------------
FROM golang:1.27-bookworm@sha256:4fa7c968ba93f1635670522dbb01a2c78150443e1385746924566079f36570ea AS build
# Package that receives the build metadata (-X); must equal the module path of go.mod plus /internal/version.
ARG VERSION_PKG=github.com/myriarch/myriarch/internal/version
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
ARG DATE=unknown
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web /src/internal/webui/dist ./internal/webui/dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -tags embedui \
      -ldflags "-s -w \
        -X ${VERSION_PKG}.Version=${VERSION} \
        -X ${VERSION_PKG}.Commit=${COMMIT} \
        -X ${VERSION_PKG}.BuildDate=${DATE}" \
      -o /out/myriarchd ./cmd/myriarchd
# The distroless base has no shell: the data directory is made here and copied with its owner into the runtime image.
RUN mkdir -p /out/data && chmod 0750 /out/data

# ---- 3. Runtime -------------------------------------------------------------------------
FROM gcr.io/distroless/static:nonroot@sha256:e2e927ec666bae08560abb3c55d0659eceabb657f56b6782ab500a9fc7f555e3
LABEL org.opencontainers.image.title="myriarchd" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.description="OpAMP fleet manager for OpenTelemetry Collectors"
COPY --from=build /out/myriarchd /myriarchd
# License files (Apache-2.0 and the notices of bundled software travel with the image): /usr/share/licenses/myriarch/
COPY --chmod=0644 LICENSE /usr/share/licenses/myriarch/LICENSE
COPY --chmod=0644 THIRD_PARTY_NOTICES /usr/share/licenses/myriarch/THIRD_PARTY_NOTICES
# empty data directory (GitOps clone, artifact cache, dev mode state) for the user of the image: 0750, 65532:65532
COPY --from=build --chown=65532:65532 /out/data /var/lib/myriarchd
USER 65532:65532
# 8080: UI, REST, OpAMP (WebSocket) - 9090: Prometheus metrics
EXPOSE 8080 9090
ENTRYPOINT ["/myriarchd"]
CMD ["serve", "--config", "/etc/myriarchd/myriarchd.yaml"]
