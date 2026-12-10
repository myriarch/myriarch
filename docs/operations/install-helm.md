---
title: "Install with Helm"
weight: 40
description: "Install the Myriarch server on Kubernetes with the Helm chart: image, database, first sign-in, GitOps repository, access for agents and enrollment tokens."
---

This guide installs `myriarchd` on Kubernetes with the Helm chart `deploy/helm/myriarch`: two replicas, an external
PostgreSQL database, a GitOps repository over HTTPS and access for agents through a Gateway API `HTTPRoute`. It builds up
the values file step by step; the complete production profile is
[`deploy/helm/myriarch/examples/production.yaml`](../../deploy/helm/myriarch/examples/production.yaml). CI renders it with
every change of the chart and installs it on kind.

> **Support level.** The server chart is beta from v0.2.0; it was experimental in v0.1.0 ([ADR-0021](../adr/0021-publication-gates-and-v0-1-0-scope.md),
> [Support levels and tested platforms](tested-platforms.md)). v0.1.0 installs the chart from a checkout of the repository at a release tag; from v0.2.0 the chart is also a signed OCI
> artifact ([below](#install-the-signed-oci-chart)). Read the [production checklist](production-checklist.md) before you rely
> on an installation.

## Prerequisites

- **Kubernetes 1.30 or newer** (`kubeVersion` of the chart), with a CNI that enforces NetworkPolicies, `kubectl` and
  Helm. CI renders the chart with Helm 4 (the version is pinned in `ci/versions.env`).
- **PostgreSQL 15 or newer** that you operate or buy as a managed service: a database that the role of the server owns, a
  direct connection and 96 free connections for two replicas ([Prepare the database](#prepare-the-database)). **Not behind
  PgBouncer in transaction pooling mode**: the server uses `LISTEN`/`NOTIFY` and session advisory locks for the leader
  election.
- **Access for agents outside the cluster:** a Gateway API `Gateway` (recommended) or an ingress controller, with
  WebSocket support, long timeouts and TLS. OpAMP connections stay open permanently.
- **Outbound HTTPS** from the pods to GitHub (the release tracker and the collector downloads) or to an artifact mirror, and
  to your Git server ([every destination](network-and-firewall.md#outbound-from-the-server)).

## Prepare the database

### Version and role

The server needs PostgreSQL 15 or newer; the tests run against PostgreSQL 15 and 17. Give it a role that owns its database and
nothing more: no superuser, no `CREATEDB` and no `CREATEROLE`. The migrations create their tables in the schema `public`, and
from PostgreSQL 15 on only the owner of the database may create objects there. As an administrator of the database server,
in `psql`:

```sql
CREATE ROLE myriarch LOGIN;
CREATE DATABASE myriarch OWNER myriarch;
```

Set the password of the role with `\password myriarch`: `psql` asks for it without echo and sends it hashed, so that the
password appears neither in your shell history nor in the log of the database. An administrator who is not a superuser can
create a database only for a role that it is a member of: run `GRANT myriarch TO CURRENT_USER;` first.

### Database connections

Each replica opens at most `config.database.maxConns` + 4 connections:

- its pool (`config.database.maxConns`, 20 by default);
- two pools of at most two connections each, for the listener of the event bus and for the leader lock, which normally hold one each.

The migrations at start use a pool of two connections that is closed before the listener and the lock start. During a
rolling update, the old Pods keep their connections until they have stopped while the new Pods start, so up to twice
`replicaCount` Pods are connected at the same time.

Plan for 2 × `replicaCount` × (`config.database.maxConns` + 4) connections of the server: 96 with two replicas and the
defaults. That is on top of your other clients and the connections that PostgreSQL reserves within `max_connections`. A
`CONNECTION LIMIT` on the role or the database must allow as many. With a tight `max_connections`, lower
`config.database.maxConns`; the server accepts 5 or more.

### Connection poolers

Connect the server directly to PostgreSQL. A pooler in transaction mode breaks `LISTEN`/`NOTIFY` and the session advisory
lock of the leader election. A pooler in session mode works only if it passes the startup parameters of the server on to
PostgreSQL:

- on every connection: `application_name`, `statement_timeout` (`config.database.statementTimeout`, 15 seconds by default) and `idle_in_transaction_session_timeout` (60 seconds);
- on the sessions of the event bus and the leader lock, also: `tcp_keepalives_idle`, `tcp_keepalives_interval`, `tcp_keepalives_count` and `tcp_user_timeout`.

A pooler that refuses one of them stops the start of the server. By default PgBouncer refuses all of them except
`application_name`. With `ignore_startup_parameters` it accepts them but drops them, and the server then runs without its
timeouts. A pooler that keeps its own connections to PostgreSQL can also hide the failure of a replica, so behind it the
failover bound of `ha.leaderSessionTimeout` does not hold ([High availability](high-availability.md#how-long-a-failover-takes)).

### TLS with a private CA

Use `sslmode=verify-full`. Without `sslrootcert`, the server checks the certificate of the database against the public root
CAs that are built into it. For a certificate from a private CA, your own or your provider's, put the CA certificate into
the Secret next to the connection string and name its file in the connection string. The chart mounts the Secret at
`/etc/myriarchd/secrets`:

```text
postgres://myriarch:<password>@pg.example.com:5432/myriarch?sslmode=verify-full&sslrootcert=/etc/myriarchd/secrets/database-ca.crt
```

When you create the Secret in [Install with the minimal values](#install-with-the-minimal-values), add
`--from-file=database-ca.crt=database-ca.crt` to the `kubectl create secret` command. The server reads the file at start.
After a change of the Secret, `helm upgrade` rolls the Pods (`secretChecksum`); without an upgrade, run
`kubectl -n myriarch rollout restart deployment/myriarch`.

## Get the chart and the image

The chart is part of the repository. Take the tag of the release you want to install; the default image of the chart is
`ghcr.io/myriarch/myriarch:<appVersion of the tag>`:

```bash
TAG=v0.4.1           # the release you install; the newest one is on https://github.com/myriarch/myriarch/releases
git clone --depth 1 --branch "${TAG}" https://github.com/myriarch/myriarch.git
```

The images `ghcr.io/myriarch/myriarch` (the server) and `ghcr.io/myriarch/myriarch-updater` are published with the tags
`X.Y.Z` and `X.Y` (`X.Y.Z-rc.N` for release candidates). There is no tag `latest`. **They exist from v0.1.0-rc.3 on.** Pin
the image by digest in production (`image.digest`, see below).

### Install the signed OCI chart

> **Available from v0.2.0.** The chart of v0.1.0 is not published as an OCI artifact; install it from the checkout above.

From v0.2.0 on, every release publishes the chart as an OCI artifact at `oci://ghcr.io/myriarch/charts/myriarch`. Its version
is the version of the release without the `v` (`0.4.1`, or `X.Y.Z-rc.N` for a release candidate), and so is its `appVersion`. The release workflow writes
the digest of the signed server image into the chart before it packages it, so the chart references the server image **by digest**
and the signature of the chart covers the image that your cluster pulls. `image.tag` has no effect on this chart; to run another
image, set `image.digest` (or `image.registry`, `image.repository` and `image.digest` for a mirror).

Verify the chart before you install it (the identity is the one of the release files, see
[Verify a release](../security/verify-releases.md#verify-the-helm-chart)):

```bash
VERSION=0.4.1                     # the release you install
CHART_DIGEST="$(crane digest "ghcr.io/myriarch/charts/myriarch:${VERSION}")"
cosign verify "ghcr.io/myriarch/charts/myriarch@${CHART_DIGEST}" \
  --certificate-identity "https://github.com/myriarch/myriarch/.github/workflows/release.yml@refs/tags/v${VERSION}" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
helm install myriarch oci://ghcr.io/myriarch/charts/myriarch --version "${VERSION}" -n myriarch --create-namespace \
  -f myriarch-values.yaml
```

The commands for the values file and the Secrets are in the sections below; replace the path of the checkout with the OCI
reference and add `--version`. `helm show values oci://ghcr.io/myriarch/charts/myriarch --version "${VERSION}"` prints the
defaults, and the [chart README](../../deploy/helm/myriarch/README.md#values) lists every value with its type and default.

### Registry and repository of the image

> **Available from v0.2.0.** The chart of v0.1.0 has the registry in `image.repository` and no `image.registry`.

The chart builds the image reference from these values:

| Value | Default | Meaning |
|---|---|---|
| `image.registry` | `ghcr.io` | Registry host with an optional port (`registry.example.com:5000`). |
| `image.repository` | `myriarch/myriarch` | Repository without the registry host. |
| `image.tag` | the `appVersion` of the chart | Tag of the image. |
| `image.digest` | empty | `sha256:` and 64 hexadecimal characters. When set, the image is `<repository>@<digest>` and the tag is ignored. |
| `global.imageRegistry` | not set | Replaces `image.registry`, so that a parent chart can point all images to a mirror. |

If your cluster pulls from a mirror of `ghcr.io`, set the registry and keep the repository; pin the image with `image.digest`
as described above:

```yaml
image:
  registry: registry.example.com
```

A repository that starts with a registry host is used as it is, and then neither `image.registry` nor `global.imageRegistry`
applies. The first path segment is a registry host when it contains a `.` or a `:` or is `localhost`. The values of v0.1.0
(`image.repository: registry.example.com/myriarch/myriarch`) are of that form and render the same image as before. A repository
**without** a host takes `image.registry` now. If you set such a repository to pull through the default registry of your
container runtime, set `image.registry: ""` as well. The schema ([below](#the-values-schema)) refuses a registry with a scheme
or a path, and a repository with a tag, a digest or upper case letters.

### Build the image yourself

The published release images are the supported way to install: they are built from the release archives that the release
workflow signs, and they are an index for `linux/amd64` and `linux/arm64`. Build an image yourself only to run an unreleased
commit, or when your cluster cannot pull from `ghcr.io` and you do not mirror the release image. The script needs no
container runtime, but it needs the build toolchain of the repository (Go, Node.js and pnpm, see
[Local development](../getting-started/local-dev.md#prerequisites); the script builds the web UI when it is missing) and
`python3`. It compiles the binaries from your work tree, packs them into a `FROM scratch` image and pushes it to your own
registry with `crane`; the work tree must be clean (`ALLOW_DIRTY=1` overrides this for experiments). The script never pushes
to `ghcr.io/myriarch/*`, which belongs to the release workflow.

```bash
make tools TOOLS=crane                                         # installs crane into .cache/bin
IMAGE_REPO=registry.example.com/myriarch/myriarch scripts/build-image-crane.sh login USER < token-file
IMAGE_VARIANT=release IMAGE_REPO=registry.example.com/myriarch/myriarch scripts/build-image-crane.sh | tee image.out
sed -n 's/^IMAGE_DIGEST=//p' image.out
```

The last command prints the `sha256:...` digest of the pushed image. Use it in the installation with
`--set image.registry=registry.example.com --set image.repository=myriarch/myriarch --set image.digest=sha256:...` (or with the
repository in the form `registry.example.com/myriarch/myriarch` and no registry). Use
`IMAGE_VARIANT=release`: the default variant `dev` is for `myriarchd dev` and holds the embedded PostgreSQL and test
fixtures, and a production installation does not need them. The image is built for one platform, `linux/amd64`;
`IMAGE_PLATFORM=linux/arm64` builds an arm64 image with a tag that ends in `-arm64`. There is no multi-platform index.

The image has the same files, user and entry point as the release image, but it is built from your work tree. It differs
in the metadata (its working directory is `/opt/myriarch`, the labels differ), it has one platform and it carries no
SBOM:

- **User:** `65532:65532`, the user the chart runs the pod as (`podSecurityContext.runAsUser`). The image has no shell and
  no package database.
- **Programs:** `/usr/local/bin/myriarchd` is the entry point, with the default arguments `serve --config
  /etc/myriarchd/myriarchd.yaml`; `/usr/local/bin/myrctl` and `/usr/local/bin/myriarch-sim` are next to it.
- **Data:** the example repositories below `/opt/myriarch/examples` and the licenses below `/usr/share/licenses/myriarch`,
  all world-readable.
- **Data directory:** the empty directory `/var/lib/myriarchd` (mode `0750`, owned by `65532:65532`). The chart mounts its
  data volume there (an `emptyDir` or a PVC, `persistence.enabled`) and puts the GitOps clone and the artifact cache below
  it; the volume is group-writable for the pod through `fsGroup: 65532`.
- **Scratch space:** an empty `/tmp`. The chart mounts an `emptyDir` there and keeps the root file system read-only.

`IMAGE_VARIANT=release scripts/build-image-crane.sh layout` lists the files of the image without building anything.
`scripts/build-image-crane.sh` documents all variables and its output; read the header of the script in your checkout
rather than relying on this page for details of options.

## Install with the minimal values

The chart installs with its defaults once two things exist: a Secret with the database connection string and the
external URL of the server. Create the namespace and the Secret. The commands read the connection string without echo,
so that it does not appear in your shell history or on the screen, and write it to a file that only you can read. Paste
the string at the prompt (for example `postgres://myriarch:<password>@pg.example.com:5432/myriarch?sslmode=verify-full`)
and press Enter. The prompt is the only line of its block, so that a shell that runs a pasted block line by line cannot
take the next line as input:

```bash
printf 'Connection string of the database: '; read -rs DSN; echo
```

Run the next block after the prompt has returned:

```bash
kubectl create namespace myriarch
(umask 077; printf '%s' "$DSN" > database-dsn)
unset DSN
kubectl -n myriarch create secret generic myriarch-secrets --from-file=database-dsn=database-dsn
rm database-dsn
```

Write the values file `myriarch-values.yaml`:

```yaml
config:
  server:
    publicUrl: https://fleet.example.com
```

and install the chart from the checkout:

```bash
helm install myriarch ./myriarch/deploy/helm/myriarch -n myriarch -f myriarch-values.yaml
kubectl -n myriarch rollout status deploy/myriarch
```

(With a self-built image add `--set image.registry=... --set image.repository=... --set image.digest=sha256:...`.) The server
runs in production mode, never in dev mode. It applies the database migrations at its first start. `helm install` prints notes
that repeat the commands below. Without an `HTTPRoute`, `Ingress` or `Route` nothing is reachable from outside the cluster yet.

## Sign in

Until you configure single sign-on, the login is the bootstrap admin, a break-glass administrator that the chart creates
with a one-time token. Open the UI through a port-forward (the NetworkPolicy does not affect it):

```bash
kubectl -n myriarch port-forward svc/myriarch 8080:8080     # then open http://localhost:8080
```

Read the token (the command does not print it anywhere else) and paste it into the bootstrap admin form on the login
page:

```bash
kubectl -n myriarch get secret myriarch-bootstrap -o jsonpath='{.data.token}' | base64 -d
```

The token works for **one** sign-in. For a new one, delete the Secret and run `helm upgrade` again. For a durable
break-glass account use a bcrypt password hash in your own Secret (`bootstrapAdmin.existingSecret` and
`bootstrapAdmin.passwordHashKey`). Both modes, the audit events and the network protection of the sign-in path are described in
[Authentication](authentication.md#2-bootstrap-admin).

## Connect the GitOps repository

Git is the source of truth for blueprints, fleets and rollout policies. Start with an empty repository on your Git server
and fill it from the template, as described in [`gitops-template/README.md`](../../gitops-template/README.md). Create a
read-only access token for the repository and add it to the Secret under the key `git-token`. The patch keeps the
existing keys. The token is read without echo and goes through a temporary file that only you can read, instead of a
command line argument or your shell history. The prompt has a block of its own:

```bash
printf 'Git token: '; read -rs TOKEN; echo
```

Run the next block after the prompt has returned:

```bash
(umask 077; printf '{"stringData":{"git-token":"%s"}}' "$TOKEN" > git-token-patch.json)
unset TOKEN
kubectl -n myriarch patch secret myriarch-secrets --type merge --patch-file git-token-patch.json
rm git-token-patch.json
```

The dialog **Connect repository** of the web UI generates the values and a command for your repository ([details](../concepts/gitops.md#connect-a-repository)).

Then add the GitOps settings to `myriarch-values.yaml`:

```yaml
config:
  server:
    publicUrl: https://fleet.example.com
  gitops:
    enabled: true
    repoUrl: https://git.example.com/fleet/fleet-config.git
    path: config
    auth:
      tokenFile: /etc/myriarchd/secrets/git-token
```

`path` is the directory that holds the objects: `config` for a repository made from the template. A Git server at a private address is refused until you allow its range in `config.outbound.allowedCidrs` (for example
`[198.51.100.0/24]`). Apply the change:

```bash
helm upgrade myriarch ./myriarch/deploy/helm/myriarch -n myriarch -f myriarch-values.yaml
```

Open the *GitOps* page of the UI. It shows the state of the synchronization and the revision that the server applied; the
same information is in `GET /api/v1/gitops/status`. A repository with errors is not applied; the page lists the issues. If
you want to check a repository before it reaches the server, use `myrctl validate`
([Validate a GitOps repository](../tasks/validate-a-gitops-repository.md)).

## Make the server reachable for agents

Collectors and users reach the server through the Gateway. The chart creates the `HTTPRoute`, not the Gateway. Ingress
controllers and OpenShift work too: the overlays in `deploy/helm/myriarch/examples/` (for example
[`ingress-traefik.yaml`](../../deploy/helm/myriarch/examples/ingress-traefik.yaml); there are also
`ingress-haproxy.yaml`, `ingress-f5-nginx.yaml` and `openshift.yaml` with a Route, and `ingress-nginx.yaml` as a legacy
example, because ingress-nginx is no longer maintained) replace the `httpRoute` block. By default the chart requires
three settings, because the server must trust the forwarded headers of the proxy only:

- `config.server.trustedProxies`: the addresses the server sees the connections from, that is the pods of the Gateway or
  ingress controller (not the address of the load balancer);
- `networkPolicy.ingress.from`: the namespace of those pods, so that port 8080 is open to them only;
- `networkPolicy.ingress.allowSameNamespace: false`, because any other pod of the namespace could forge the forwarded
  headers otherwise.

Rendering fails with a message that names the value if one of them is missing. Two exceptions exist: `httpRoute` and
`ingress` accept an empty `trustedProxies` only with `allowWithoutTrustedProxies: true` (the client address is then not
evaluated), and the OpenShift Route adds the namespace of the router to the NetworkPolicy by itself. The agents then connect to
`wss://fleet.example.com/v1/opamp`.

Three more checks run when the chart renders, whether or not a route is enabled; the first two fail the render, and the third prints a warning in the notes of `helm install` and `helm upgrade` (`helm template` does not print the notes; `helm install --dry-run=client` does) while an Ingress, HTTPRoute or Route is rendered:

- **Trusted proxies need a policy that limits port 8080.** While `config.server.trustedProxies` or `config.opamp.clientCertHeader`
  is set and `networkPolicy.enabled` is false, rendering fails. Enable the NetworkPolicy of the chart, or set
  `networkPolicy.allowTrustedProxiesWithoutPolicy: true` to confirm that an equivalent policy outside the chart lets only the
  permitted sources reach port 8080.
- **An external Service type is a deliberate choice.** `service.type: LoadBalancer` or `NodePort` fails the render unless
  `service.allowExternalType: true` is set. Limit the sources with `service.loadBalancerSourceRanges` (LoadBalancer only) and
  set `service.externalTrafficPolicy` (`Cluster` or `Local`) if you need it.
- **The public URL matches an edge host name.** The host of `config.server.publicUrl` should be one of `ingress.hosts[].host`,
  `httpRoute.hostnames` or the host of the OpenShift Route (`openshift.route.host`, which defaults to the host of the public
  URL), whichever the chart renders. More host names are fine, and a wildcard host name (`*.example.com`) covers the hosts below it. A miss prints a warning in the notes of `helm install` and
  `helm upgrade` and the render succeeds; from v0.6.0 it fails the render. Align the two values.

The metrics are served by their own Service `<fullname>-metrics` (type `ClusterIP`, port `service.metricsPort`), so that the type
of the main Service does not publish them while `config.server.metricsListenAddr` keeps its own port (the default `:9090`). The production profile of this guide, with the sections from above, the route, the
push webhook ([below](#push-webhook)), a password for the bootstrap admin and a declared enrollment token (next section):

```yaml
# deploy/helm/myriarch/examples/production.yaml
replicaCount: 2
podDisruptionBudget:
  enabled: true
  minAvailable: 1

config:
  server:
    publicUrl: https://fleet.example.com
    # REPLACE: the addresses myriarchd sees the connections from (the Gateway pods)
    trustedProxies:
      - 192.0.2.0/24
  gitops:
    enabled: true
    repoUrl: https://git.example.com/fleet/fleet-config.git
    path: config
    auth:
      tokenFile: /etc/myriarchd/secrets/git-token
    webhookSecretFile: /etc/myriarchd/secrets/gitops-webhook-secret

bootstrapAdmin:
  existingSecret: myriarch-bootstrap-admin
  tokenKey: ""
  passwordHashKey: password-hash

httpRoute:
  enabled: true
  parentRefs:
    - name: gateway
      namespace: gateway-system
  hostnames:
    - fleet.example.com
  tlsTerminatedAtGateway: true

networkPolicy:
  ingress:
    from:
      - namespaceSelector:
          matchLabels:
            kubernetes.io/metadata.name: gateway-system
    allowSameNamespace: false

enrollmentTokens:
  - name: linux-hosts
    labels:
      environment: production
```

(The file in the repository carries comments, including a commented block for single sign-on. `fleet.example.com`,
`git.example.com` and `192.0.2.0/24` are documentation placeholders.) The profile expects the Secret `myriarch-bootstrap-admin`
with the key `password-hash` (the bcrypt hash of the password, made with `myriarchd auth hash-password`) next to
`myriarch-secrets`, which also holds `git-token` and `gitops-webhook-secret`; skip the lines for the webhook and the
bootstrap password if you do not use them. Create the bootstrap Secret before the upgrade:

```bash
read -rs -p 'Password of the admin (12 to 72 bytes): ' PASSWORD; echo
```

```bash
printf '%s' "$PASSWORD" | myriarchd auth hash-password > password-hash \
  && kubectl -n myriarch create secret generic myriarch-bootstrap-admin --from-file=password-hash=password-hash
rm -f password-hash; unset PASSWORD
```

The file's `tlsTerminatedAtGateway: true` confirms that the Gateway listener terminates TLS; the chart cannot
check it. Find the pod addresses of your Gateway with `kubectl get pods -o wide` in its namespace and replace
`192.0.2.0/24`. Check the file before you apply it (next sections), then:

```bash
helm upgrade myriarch ./myriarch/deploy/helm/myriarch -n myriarch -f myriarch-values.yaml
```

## Push webhook

The server polls the repository every minute. A push webhook makes it fetch at once. Create a random secret, add it to
`myriarch-secrets` under the key `gitops-webhook-secret` (the same way as the token above) and set
`config.gitops.webhookSecretFile: /etc/myriarchd/secrets/gitops-webhook-secret`, as in the profile. Then add a webhook to the
repository:

- **URL:** `server.publicUrl` plus `/api/v1/gitops/webhook`, for example `https://fleet.example.com/api/v1/gitops/webhook`.
- **Secret:** the value of `gitops-webhook-secret`.
- **Events:** push events. The server accepts push events of the configured repository and branch, with the body as JSON or in
  GitHub's default form encoding. Other deliveries are ignored or refused, and audited.
- **GitLab CI:** the template of the GitOps repository has the job `notify-myriarchd`, which calls the URL after a push, see
  [`gitops-template/README.md`](../../gitops-template/README.md).

GitHub and GitLab access tokens expire. A new token needs no restart: the server reads the token file on every fetch. Update
the key `git-token` of the Secret (the patch command above); the kubelet syncs the mounted file within about a minute, and the
next fetch uses it.

The optional key `github-token` is a GitHub token for the release tracker. Without it GitHub allows 60 requests an hour for
each address, and all clients behind one address share them (NAT, proxy); the tracker then pauses and the server does not learn
new collector versions, see [Troubleshooting](troubleshooting.md#server-and-gitops). With the token the limit is 5,000 an hour.
The token needs read access to public repositories and nothing else. Add it to `myriarch-secrets` under the key `github-token`
(the same way as the token above), set `config.releases.tokenFile: /etc/myriarchd/secrets/github-token` (the key alone has no
effect) and run `helm upgrade`.

## Enrollment tokens and collectors

Collectors present an enrollment token when they connect. The block `enrollmentTokens` of the values above declares a
token: the chart generates the Secret `myriarch-enrollment-linux-hosts` with a random token and the server registers it
at its start, with the label `environment=production` that every collector inherits. Read it with:

```bash
kubectl -n myriarch get secret myriarch-enrollment-linux-hosts -o jsonpath='{.data.token}' | base64 -d
```

You can also create tokens in the UI (*Settings*, tab *Tokens*, section *Enrollment tokens*). Declared tokens show `config` as their creator.
Generated values survive upgrades, but a tool that renders the chart without cluster access (`helm template` in Argo CD
or Flux) would generate a new value on every render: use `enrollmentTokens[].existingSecret` there.

- **Hosts** (Linux servers, Windows): [Connect a host](../tasks/connect-a-host.md) installs the supervisor, the collector
  and the updater and enrolls them with such a token.
- **Collectors in Kubernetes:** [Installing collectors with Helm](install-collector-helm.md) describes the
  chart `myriarch-collector`, which runs the unchanged upstream images next to the `myriarch-updater` image.

## Single sign-on

The bootstrap admin is meant for the initial setup. Configure OpenID Connect as described in
[Authentication](authentication.md) (recipes for Keycloak, Dex, Microsoft Entra ID, Okta, authentik, Zitadel and Google),
then switch the bootstrap admin off with `bootstrapAdmin.enabled=false`, or keep it as a break-glass account with a
password hash in a vault (`keepWithOidc: true`). With OIDC enabled and no `keepWithOidc`, the chart no longer mounts the
bootstrap credentials and the server deactivates the account.

## The values schema

> **Available from v0.2.0.** The chart of v0.1.0 has no schema and ignores a key that it does not know.

The chart ships a strict schema for its values,
[`values.schema.json`](../../deploy/helm/myriarch/values.schema.json). Helm checks your values against it in `helm install`,
`helm upgrade`, `helm template` and `helm lint`, before it renders anything, and stops with the path of the value that does not
fit. The wording depends on the Helm version; Helm 4 prints, for a misspelled key:

```text
Error: values don't meet the specifications of the schema(s) in the following chart(s):
myriarch:
- at '/config/server': additional properties 'listenAdr' not allowed
```

The schema refuses:

- **A key that the chart does not know**, also inside `config`, where the keys are those of the
  [configuration reference](../reference/configuration.md). A misspelled setting used to be ignored without a word.
- **A value of the wrong type** or in the wrong form: a word for a port, a string for a list, a registry with a scheme, a digest
  without `sha256:`, a Kubernetes name with an underscore, a quantity such as `lots`, or a duration without a Go unit
  (`shutdownTimeout: 30` and `audit: 30d` are errors; write `30s` and `720h`). A switch must be a boolean: a template counts the
  string `"false"` as true, so `ingress.allowWithoutTls: "false"` used to switch the TLS check of the Ingress off.
- **A secret as a value.** The schema has no key for a database DSN, an OIDC client secret, a webhook secret, the URL of a
  notification channel or an enrollment token. Put them into the Secret and use the `*File` settings
  (`database.dsnFile`, `auth.oidc.clientSecretFile`, `gitops.webhookSecretFile`, `notifications.channels[].urlFile`); a declared
  token in `enrollmentTokens` names a Secret or is generated, and a Secret reference that looks like an enrollment token
  (`myre_...`) is refused.
- **Keys that the chart generates or does not offer:** `config.auth.bootstrapAdmin` and `config.opamp.enrollmentTokens`
  (use `bootstrapAdmin` and `enrollmentTokens` at the top level) and the development mode (`config.dev`, `config.auth.devLogin`).

A parent chart that includes this chart as a dependency passes its values under the name of the dependency (`myriarch:`), and
Helm checks them against the same schema. The key `enabled`, which the usual `condition: myriarch.enabled` reads, and the shared
values under `global` are accepted; any other key that the chart does not know is refused there as well.

It does not judge whether a configuration makes sense, and it does not relate values to each other. The templates still stop an
Ingress without `trustedProxies`, and `myriarchd config validate` ([below](#check-before-you-deploy)) still checks the rendered
configuration. Helm can skip the schema with `--skip-schema-validation`; the checks of the templates remain, but a misspelled key
is then ignored again, so use the flag only to get past a finding while you investigate it.

**Before you upgrade from v0.1.0,** run `helm lint` or `helm template` with your values file and the chart of the new release.
If the release was installed with `--set` or upgraded with `--reuse-values`, write its values to a file first:
`helm get values myriarch -n myriarch -o yaml > myriarch-values.yaml`. Values that the old chart ignored can fail now. Typical
findings and what to do:

| Finding | What to do |
|---|---|
| `additional properties 'x' not allowed` | The chart never read this key. Correct the spelling or remove it. |
| `got number, want string`, `got string, want integer` | Use the type of the setting. A duration is a string with a unit (`30s`), a port is a number. Quote numbers that must stay strings (`--set-string`). |
| A key of `config` that you took from the configuration file of a standalone server | Use only the keys of the configuration reference; the settings that the chart generates or refuses (above) have top-level values or are not available. |
| `config.database.dsn` or another secret as a value | Move the secret into the Secret and set the `*File` setting. The chart refused to render such values into the ConfigMap before as well. |

The hand-written part of the schema is `values.schema.source.yaml` next to it; `make docs-gen` assembles the JSON file from it and
from `internal/config` ([Development guide](../development.md#generated-references)).

## Check before you deploy

The chart and the rendered server configuration can be checked without a cluster and without secrets. You need `helm`,
`yq` (mikefarah, version 4) and a `myriarchd` binary: `make tools TOOLS="helm yq"` in the checkout installs the first two
into `.cache/bin`, and `make web-build && make build` builds `bin/myriarchd`:

```bash
helm lint ./myriarch/deploy/helm/myriarch -f myriarch-values.yaml
helm template myriarch ./myriarch/deploy/helm/myriarch -n myriarch -f myriarch-values.yaml \
  | yq 'select(.kind == "ConfigMap").data["myriarchd.yaml"]' > myriarchd.yaml
bin/myriarchd config validate --config myriarchd.yaml --skip-files
```

`helm lint` and `helm template` check the values against the schema first, and the templates check the exposure settings (see
[Make the server reachable for agents](#make-the-server-reachable-for-agents)). `helm template` does not print the notes of the
chart; `helm install --dry-run=client --generate-name ./myriarch/deploy/helm/myriarch -f myriarch-values.yaml` prints them, with the
warning about the public URL, and needs no cluster. `config validate` applies the checks of
`myriarchd serve` (it refuses what the server refuses) and with `--skip-files` it does not need the secret files. Then read the
[production checklist](production-checklist.md). For OIDC, see [Authentication](authentication.md); for an
artifact mirror, see [Air-gapped installation](air-gapped.md).

## Test the installation

**Available from v0.2.0.** `helm test` checks the running server through its Service:

```bash
helm test myriarch -n myriarch
```

The test runs one Pod with the image of the server and the command `myriarchd healthcheck`. `GET /readyz` must answer 200, and a
WebSocket upgrade at the OpAMP path must be refused with 401, which shows that the route and the authentication are in place; the Pod
needs no credential for that. The command sends no OpAMP message, so the test registers no agent, and the server counts it as one
unauthorized OpAMP connect per run. The Pod exists only while the test runs and follows the restricted Pod Security profile. For a
complete handshake create an enrollment token for the test only, put it into a Secret and set `tests.token.existingSecret`; the
[README of the chart](../../deploy/helm/myriarch/README.md#helm-test) describes the opt-in and the messages of a failed test.

The values of this guide set `trustedProxies`, so the NetworkPolicy has **no rule for the test Pod** (a rule would admit every pod that
carries its labels, and those settings are safe only while no pod of the namespace reaches port 8080 directly), and the test cannot
connect: it fails with `readyz failed: cannot reach ...: no answer within 10s`. If you accept that, add the test Pod to the sources
of `networkPolicy.ingress.from`, as the [README of the chart](../../deploy/helm/myriarch/README.md#network-access-of-the-test) shows.
`helm template | kubectl apply` creates the test Pod as an ordinary Pod: add `--skip-tests`, or set `tests.enabled: false`.

Without `trustedProxies` and `clientCertHeader`, and with `networkPolicy.ingress.allowSameNamespace: false`, the chart adds a source for
the test Pod instead, and every pod that carries its labels can reach port 8080. To keep the NetworkPolicy of v0.1.0, in which no pod of
the namespace reaches port 8080 unless `networkPolicy.ingress.from` names it, set `tests.enabled: false`.

With the Prometheus Operator, `prometheusRule.enabled: true` (and `prometheusRule.labels` for the label that your Prometheus resource
selects rules by) adds the alerts of the server; see [Alerting rules](../../deploy/helm/myriarch/README.md#alerting-rules).

`helm upgrade --reuse-values` renders the chart with the values of the installed release in place of its own defaults. The values of a
release of v0.1.0 have neither `tests` nor `prometheusRule`, so the chart then renders as v0.1.0 did, without the test Pod, without a
NetworkPolicy source for it and without the PrometheusRule; `--set tests.enabled=true` on top of them gives a Pod without requests and
limits. To get the defaults of the new chart, upgrade with `--reset-then-reuse-values` or with a values file (`helm get values`, see
[The values schema](#the-values-schema)).

## Upgrade and uninstall

Upgrade from the checkout of a newer tag, with the same values file; read the changelog of the release first:

```bash
git -C myriarch fetch --depth 1 origin tag <newer tag>
git -C myriarch checkout <newer tag>
helm upgrade myriarch ./myriarch/deploy/helm/myriarch -n myriarch -f myriarch-values.yaml
```

**Back up the database before every upgrade.** The server applies new database migrations at its start. A database that a newer
version has migrated must not be used with v0.1.0 again, because v0.1.0 does not check the schema and would start on it without a
word: going back to v0.1.0 means restoring the backup, and a rollback to it is not supported. From v0.2.0 on the database records a compatibility level, and the server checks
it at start: it refuses to start on a schema that it cannot work with, with an error that names the schema version and the levels
(see [Troubleshooting](troubleshooting.md)), and it starts with a warning on a newer schema that is still compatible. A
`helm rollback` between versions that have this check therefore works as long as the migrations since then were compatible.

**Upgrade notes for v0.5.0.** Two checks of the chart can stop the render of values that worked before, a third warns, and each names the value
that clears it ([Make the server reachable for agents](#make-the-server-reachable-for-agents)):

- trusted proxies or `config.opamp.clientCertHeader` with the NetworkPolicy off: enable `networkPolicy` or set `networkPolicy.allowTrustedProxiesWithoutPolicy`;
- a `LoadBalancer` or `NodePort` Service: set `service.allowExternalType` and for a `LoadBalancer`, consider `service.loadBalancerSourceRanges`;
- a public URL whose host is not an edge host name: a warning now, a failure from v0.6.0.

The metrics moved to the Service `<fullname>-metrics`. A scrape configuration that targets the main Service must target the metrics
Service; the ServiceMonitor of the chart does, and its series keep their `job` label. A scrape configuration of your own takes `job`
from the Service name (`<fullname>-metrics`); set `job` to `<fullname>` with a relabeling, as the ServiceMonitor of the chart does, so
that the alert rules match.

From v0.2.0 on the chart validates its values against a strict schema: run `helm lint` with your values file before the upgrade
([The values schema](#the-values-schema)). The steps for the move from the chart of v0.1.0 are in the
[upgrade notes for v0.2.0](upgrade-to-v0-2-0.md#helm-chart); the general guide is [Upgrade myriarch](upgrade.md).

`helm uninstall myriarch -n myriarch` removes what the chart created, including the generated Secrets (the bootstrap
token and the declared enrollment tokens). It keeps the Secret `myriarch-secrets`, the namespace and every external
Secret you referenced with `existingSecret`, and the database with all its data. Delete the database yourself if you want
a fresh start.

An uninstall does **not** revoke enrollment tokens. The token records live in the database, and the server never revokes a
declared token automatically: the old token keeps working for as long as the database exists and nobody revokes it. A
reinstall generates a new Secret with a new token value, and the server logs a warning for the old token that is no
longer configured. Do not treat a reinstall as a token rotation. To retire the old token, revoke it in the UI (*Settings*,
tab *Tokens*, section *Enrollment tokens*) or with `DELETE /api/v1/enrollment-tokens/{id}`; see
[Authentication](authentication.md#63-rotation) for a rotation.
