#!/usr/bin/env bash
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Creates/updates ci/tools/<tool>/go.mod and go.sum from the versions in ci/versions.env.
#
#   ci/tools/update.sh              all tools
#   ci/tools/update.sh cosign helm  only these
#
# Afterwards review go.mod/go.sum (read the diff: new dependencies) and commit them. Needs network access (GOPROXY).
set -euo pipefail
# shellcheck source=ci/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
load_versions

# tool -> "<module-with-cmd> <version-variable>" (no associative array: also runs with bash 3.2)
spec() {
  case "$1" in
    crane)       echo "github.com/google/go-containerregistry/cmd/crane CRANE_VERSION" ;;
    gotestsum)   echo "gotest.tools/gotestsum GOTESTSUM_VERSION" ;;
    govulncheck) echo "golang.org/x/vuln/cmd/govulncheck GOVULNCHECK_VERSION" ;;
    go-licenses) echo "github.com/google/go-licenses/v2 GOLICENSES_VERSION" ;;
    gitleaks)    echo "github.com/zricethezav/gitleaks/v8 GITLEAKS_VERSION" ;;
    yq)          echo "github.com/mikefarah/yq/v4 YQ_VERSION" ;;
    kubeconform) echo "github.com/yannh/kubeconform/cmd/kubeconform KUBECONFORM_VERSION" ;;
    kustomize)   echo "sigs.k8s.io/kustomize/kustomize/v5 KUSTOMIZE_VERSION" ;;
    helm)        echo "helm.sh/helm/v4/cmd/helm HELM_VERSION" ;;
    cosign)      echo "github.com/sigstore/cosign/v3/cmd/cosign COSIGN_VERSION" ;;
    kind)        echo "sigs.k8s.io/kind KIND_VERSION" ;;
    actionlint)  echo "github.com/rhysd/actionlint/cmd/actionlint ACTIONLINT_VERSION" ;;
    goreleaser)  echo "github.com/goreleaser/goreleaser/v2 GORELEASER_VERSION" ;;
    gh)          echo "github.com/cli/cli/v2/cmd/gh GH_VERSION" ;;
    go-winres)   echo "github.com/tc-hib/go-winres GOWINRES_VERSION" ;;
    *)           return 1 ;;
  esac
}

# Dependencies that are raised above the version the tool requires. Policy: after a version change, run
# `govulncheck -mode=binary -show verbose .cache/bin/<tool>` on the built tool and raise every module that it lists with a fixed
# version (called or not) to the lowest version that fixes all of its advisories; the standard library is fixed by the Go
# toolchain, not here. A GitHub advisory that Dependabot reports for a module the tool links, before the Go vulnerability database
# has an entry for it, is raised the same way and the line names the GHSA ID (a merged Dependabot security update of ci/tools/<tool>
# needs such a line, or the next run of this script drops it). Modules that report "Fixed in: N/A" cannot be raised. A raise never
# lowers a module: if the tool already requires an equal or newer version, the entry is skipped with a log line and is obsolete
# (remove it). GO-2026-5932 (golang.org/x/crypto/openpgp is unmaintained) is fixed by x/crypto v0.59.0, which drops the package;
# rekor before v1.5.4 imports it, so cosign and goreleaser raise rekor first. One "<module> <version>" per line, in the order of
# the raises. syft is a release download and has no module here.
raised() {
  case "$1" in
    go-winres) echo "golang.org/x/image v0.45.0" ;;  # GO-2026-6222, -5066, -5062, -5061, -4961
    crane)
      echo "github.com/klauspost/compress v1.20.2"                  # GO-2026-6865
      ;;
    gitleaks)
      echo "github.com/andybalholm/brotli v1.2.7"                   # GO-2026-6888
      echo "github.com/klauspost/compress v1.20.2"                  # GO-2026-6865
      echo "golang.org/x/text v0.41.0"                              # GO-2026-6629, -5970
      echo "golang.org/x/crypto v0.59.0"                            # GO-2026-6355, -6354, -6303, -5932
      echo "github.com/ulikunitz/xz v0.5.15"                        # GO-2025-3922, GHSA-jc7w-c686-c4v9
      echo "github.com/nwaples/rardecode/v2 v2.3.0"                 # GO-2025-4020, GHSA-rwvp-r38j-9rgg; v2.2.0 fixes it but gitleaks does not build with it, v2.2.1 and v2.2.2 fail a fuzz test
      ;;
    go-licenses)
      echo "golang.org/x/net v0.62.0"                               # GO-2026-6866, -6860, -6617, -6612, -6611, -6610, -6603, -5942, -5026 (also lifts x/text and x/mod above GO-2026-6629, -5970, -6180, -6179)
      ;;
    gotestsum)
      echo "golang.org/x/text v0.41.0"                              # GO-2026-6629, -5970
      echo "golang.org/x/mod v0.40.0"                               # GO-2026-6180, -6179
      ;;
    helm)
      echo "golang.org/x/net v0.62.0"                               # GO-2026-6866, -6860, -6617, -6612, -6611, -6610, -6603, -5026
      echo "golang.org/x/crypto v0.59.0"                            # GO-2026-6355, -6354, -6303, -5932
      echo "oras.land/oras-go/v2 v2.6.2"                            # GO-2026-6499, -6497, -5880
      ;;
    kubeconform|kustomize)
      echo "golang.org/x/text v0.41.0"                              # GO-2026-6629, -5970
      ;;
    yq)
      echo "golang.org/x/net v0.62.0"                               # GO-2026-6866, -6860, -6617, -6612, -6611, -6610, -6603
      ;;
    gh)
      echo "github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4"  # GO-2026-6278
      echo "github.com/klauspost/compress v1.20.2"                  # GO-2026-6865
      echo "golang.org/x/net v0.62.0"                               # GO-2026-6866, -6860, -6617, -6612, -6611, -6610, -6603
      echo "golang.org/x/crypto v0.59.0"                            # GO-2026-5932
      echo "go.opentelemetry.io/otel/trace v1.47.0"                 # GHSA-q7gw-24fr-5p69
      ;;
    cosign)
      echo "github.com/klauspost/compress v1.20.2"                  # GO-2026-6865, -5841
      echo "golang.org/x/net v0.62.0"                               # GO-2026-6866, -6860, -6617, -6612, -6611, -6610, -6603
      echo "google.golang.org/grpc v1.83.2"                         # GO-2026-6443, -6441, -6348, -6061
      echo "github.com/go-jose/go-jose/v4 v4.1.6"                   # GHSA-mgcc-cww5-fp2q, GHSA-4w3g-jfj2-cw2q, GHSA-vvm8-gf78-28g4
      echo "go.opentelemetry.io/otel/trace v1.47.0"                 # GHSA-q7gw-24fr-5p69
      echo "github.com/go-chi/chi/v5 v5.4.0"                        # GHSA-j6qf-3m9c-vwj3
      echo "github.com/sigstore/rekor v1.5.4"                       # drops golang.org/x/crypto/openpgp (GO-2026-5932)
      echo "golang.org/x/crypto v0.59.0"                            # GO-2026-5932
      ;;
    goreleaser)
      echo "github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4"  # GO-2026-6278
      echo "github.com/klauspost/compress v1.20.2"                  # GO-2026-6865
      echo "golang.org/x/net v0.62.0"                               # GO-2026-6866, -6860, -6617, -6612, -6611, -6610, -6603
      echo "go.opentelemetry.io/otel/sdk v1.47.0"                   # GO-2026-6505, GHSA-q7gw-24fr-5p69
      echo "github.com/go-jose/go-jose/v4 v4.1.6"                   # GHSA-mgcc-cww5-fp2q, GHSA-4w3g-jfj2-cw2q, GHSA-vvm8-gf78-28g4
      echo "github.com/sigstore/rekor v1.5.4"                       # drops golang.org/x/crypto/openpgp (GO-2026-5932)
      echo "golang.org/x/crypto v0.59.0"                            # GO-2026-5932
      ;;
    *)         return 0 ;;
  esac
}

# semver_ge a b: a >= b for plain vX.Y.Z versions (sort -V orders them correctly)
semver_ge() { [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -n 1)" = "$1" ]; }

tools=("$@"); [ "$#" -gt 0 ] || tools=(crane gotestsum govulncheck go-licenses gitleaks yq kubeconform kustomize helm cosign goreleaser kind actionlint gh go-winres)
for t in "${tools[@]}"; do
  sp="$(spec "${t}")" || die "unknown tool: ${t}"
  mod="${sp%% *}"; var="${sp##* }"
  d="${CI_DIR}/tools/${t}"; mkdir -p "${d}"
  rm -f "${d}/go.mod" "${d}/go.sum"
  printf 'module github.com/myriarch/myriarch/ci/tools/%s\n\ngo 1.26.0\n' "${t}" > "${d}/go.mod"
  ( cd "${d}" && GOFLAGS=-mod=mod GOTOOLCHAIN=local go get -tool "${mod}@${!var}" ) || die "go get -tool ${mod} failed"
  while IFS= read -r rs; do
    [ -n "${rs}" ] || continue
    rmod="${rs%% *}"; rver="${rs##* }"
    cur="$( cd "${d}" && GOFLAGS=-mod=mod GOTOOLCHAIN=local go list -m -f '{{.Version}}' "${rmod}" 2>/dev/null )" || cur=""
    if [ -n "${cur}" ] && semver_ge "${cur}" "${rver}"; then
      log "${t}: ${rmod} is already ${cur}, the raise to ${rver} is obsolete: remove it from raised() in ci/tools/update.sh"
      continue
    fi
    ( cd "${d}" && GOFLAGS=-mod=mod GOTOOLCHAIN=local go get "${rmod}@${rver}" ) || die "go get ${rs} (${t}) failed"
    log "${t}: raised ${rmod} to ${rver}"
  done < <(raised "${t}")
  # record the go.sum lines of packages that the raised modules bring into the build of the tool
  ( cd "${d}" && GOFLAGS=-mod=mod GOTOOLCHAIN=local go get -tool "${mod}@${!var}" ) || die "go get -tool ${mod} failed"
  log "${t}: ${!var}"
done
