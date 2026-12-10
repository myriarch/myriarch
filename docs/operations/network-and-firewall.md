---
title: "Network flows and firewall rules"
weight: 22
description: "Every connection of the server and its managed hosts, with port and purpose, and the firewall rules, proxy and CA settings that follow from them."
---

This page lists what reaches the server, what the server reaches, what a managed host needs and what stays on a host. Use it to
write firewall rules and to set the settings that belong to them. The [security model](../security/model.md#outbound-connections)
describes the controls behind the outbound connections, and the [hardening guide](production-checklist.md) says which settings to
set. For the components and how they connect, see the [architecture overview](../architecture.md#overview).

In the inbound and host tables, "443" stands for the port of `server.publicUrl`.

## Overview

- One port serves the web UI, the REST API, live updates, OpAMP (`/v1/opamp`), the downloads of agents and installers, `/healthz`
  and `/readyz`. It is `server.listenAddr`, default `:8080`. In Compose the container port is 8443, published as 443. The metrics
  have a second port without authentication, in plain HTTP: `server.metricsListenAddr`, default `:9090`.
- The hosts open every connection. The supervisor and the updater keep one WebSocket each to the server. The server never connects
  to a host, so a host needs no inbound rule for myriarch.
- Replicas do not talk to each other. They share PostgreSQL.
- Every outbound connection of the server except the database goes through one outbound policy. It refuses private and reserved
  addresses unless `outbound.allowedCidrs` opens them. Proxies come from the environment, or from `artifacts.proxyUrl` for the
  artifact, bundle and TUF downloads.

The smallest rule set:

| From | To | Port | Required |
|---|---|---|---|
| Managed hosts | server (or its load balancer) | TCP 443 | Always |
| Managed hosts | DNS resolver | UDP and TCP 53 | Always (the host of `server.publicUrl`, and of the proxy); through a proxy, the proxy resolves the internet names |
| Browsers | server | TCP 443 | Always |
| API clients and CI | server | TCP 443 | Optional |
| Load balancer | every replica | TCP 8080 or the TLS port of the server | With a load balancer |
| Server | PostgreSQL | TCP 5432 | Always |
| Server | DNS resolver | UDP and TCP 53 | Always |
| Server | Git server | TCP 443 or the port of the URL, or SSH | With GitOps |
| Server | GitHub (the release tracker: `api.github.com` and `raw.githubusercontent.com`, or GitHub Enterprise) or your mirror (archives, bundles) | TCP 443 | With the defaults (`install.enabled`, `releases.enabled`); a mirror replaces only the archives and bundles |
| Server | `tuf-repo-cdn.sigstore.dev` | TCP 443 | Unless `artifacts.verify.trustedRootFile` is set |
| Managed hosts | `tuf-repo-cdn.sigstore.dev` | TCP 443 | Unless the host has a trusted root file |
| Managed hosts on the manual path without `--server` | `github.com` and `*.githubusercontent.com`, or your mirror | TCP 443 | At installation and at every re-run of the installer |
| Prometheus | server | TCP 9090 | For metrics |

## Inbound to the server

| From | To | Port and protocol | Purpose | Required |
|---|---|---|---|---|
| Supervisors on the hosts | server or its load balancer | TCP 443, HTTPS with a WebSocket upgrade on `/v1/opamp` (`opamp.path`) | OpAMP: configuration, status, health and commands; one permanent connection per collector | Yes |
| Updaters on the hosts | server | TCP 443: WebSocket on `/v1/opamp`, and HTTPS downloads `GET /api/v1/artifacts/{id}/content/{filename}` | A second permanent connection, and the collector archives of updates | With the updater |
| Hosts that are being installed | server | TCP 443, HTTPS: `/api/v1/install/plan`, `/api/v1/install/bundles/{filename}` and the artifact downloads | The plan, the installer bundle, the collector and supervisor archives | With the one-command path (`install.enabled`, default on) |
| Browsers | server | TCP 443, HTTPS, including Server-Sent Events on `/api/v1/events/stream` | Web UI, REST and live updates | Yes |
| API clients and CI | server | TCP 443 | REST with API tokens | Optional |
| Git server | server | TCP 443, `POST /api/v1/gitops/webhook` | The push webhook, so that the server fetches at once | Optional; needs `gitops.webhookSecretFile` (without it the route answers 404). It adds a sync to the poll every `gitops.pollInterval` (60 s) |
| Load balancer or reverse proxy | every replica | TCP 8080 (`server.listenAddr`) or the TLS port of the server | Forwarded traffic and the health check `GET /readyz` | With a load balancer |
| Prometheus | every replica | TCP 9090, plain HTTP | `/metrics`, which has no authentication; allow it only from Prometheus | Optional |

- `server.publicUrl` is exactly the address in the browser and in the agents. The certificate names it. The OpAMP endpoint of hosts
  that are installed from the server derives from it.
- With single sign-on, browsers are also redirected to the identity provider.
- Compose publishes only 443. The database port and 9090 stay unpublished.
- Every rule to 443 also reaches the web UI, the API and `POST /api/v1/auth/bootstrap-login`, because one listener serves them
  all and a port-based firewall cannot separate paths. Separating them needs a reverse proxy or WAF with a path rule in front
  (then set `server.tls.terminatedUpstream` and `server.trustedProxies`, see below), or single sign-on with the bootstrap admin
  retired. See the recommendation to restrict network access to the bootstrap login endpoint in
  [Authentication](authentication.md#2-bootstrap-admin).

## Outbound from the server

Give every replica the same egress. The leader jobs can run on any replica: GitOps polling, the release tracker, the artifact
prefetch and the rollout engine. Each replica keeps its own artifact cache and its own installer bundles.

| From | To | Port and protocol | Purpose | Required |
|---|---|---|---|---|
| Every replica | PostgreSQL | TCP 5432 (the port of `database.dsn`) | State, the event bus (LISTEN/NOTIFY) and the leader lock; the pool of `database.maxConns` (20) plus normally two long-lived sessions (listener and leader lock, up to 4); the two migration connections at start are closed before these sessions open, so a replica holds at most `database.maxConns` + 4 | Yes |
| Every replica | DNS resolver | UDP and TCP 53 | Name resolution; the outbound policy checks the resolved address | Yes |
| Every replica | Git server (`gitops.repoUrl`) | TCP 443 or the port of the https URL, or TCP 22 or the port of an `ssh://` URL | A fetch every `gitops.pollInterval` (60 s) and after a webhook; one fetch may take up to 3 minutes | With GitOps |
| Every replica | `api.github.com` and `raw.githubusercontent.com` (`releases.githubApiUrl`, `releases.rawBaseUrl`) | TCP 443 | The release tracker polls the releases hourly and reads the changelogs | Yes for installation from the server, because the plan needs the tracker; otherwise optional (`releases.enabled`) |
| Every replica | `github.com` and the hosts it redirects to (`objects.githubusercontent.com`, `release-assets.githubusercontent.com`, in general `*.githubusercontent.com`), or a mirror (`artifacts.sourceBaseUrl`) | TCP 443 | Collector and supervisor archives with `.sha256` files and Sigstore bundles, for the artifact cache. A mirror that redirects, for example to a blob store, adds a destination: allow it and list it in `artifacts.allowedRedirectHosts`. A non-empty list replaces the GitHub asset hosts, so keep `github.com` and `*.githubusercontent.com` in it while the bundles come from GitHub | When hosts get archives from the server: every one-command installation and every updater update |
| Every replica | `github.com` (`install.bundleSourceBaseUrl`, default `https://github.com/myriarch/myriarch/releases/download`) and the same redirect hosts | TCP 443 | The installer bundles of the running release, fetched shortly after the start and on demand | While `install.enabled` |
| Every replica | `tuf-repo-cdn.sigstore.dev` (`artifacts.verify.tufRepositoryUrl` for a mirror) | TCP 443 | The Sigstore trusted root. No other Sigstore service is contacted | Unless `artifacts.verify.trustedRootFile` is set |
| Every replica | Identity provider (`auth.oidc.issuerUrl`) | TCP 443 or the port of the URL | Discovery, token exchange and keys | With single sign-on |
| Every replica | Webhook, AWX and `gitops-pr` API hosts | TCP 443 or the port of the URL | Starting collector updates. The default executor is `none`; `executors.allowedWebhookHosts` must list the hosts, and an empty list refuses all | With those executors |
| Every replica | Notification channels (`webhook`, `teams`, `slack`) | TCP 443 or the port of the URL | Notifications; production requires https | With notifications |

- The outbound policy refuses private and reserved ranges for every resolved address and at every redirect; the list is in the
  [security model](../security/model.md#outbound-connections). `outbound.allowedCidrs` opens ranges. Keep them narrow, because they
  open for every outbound client.
- The database connection is not part of this policy. The Compose database sits on the project network without an
  `outbound.allowedCidrs` entry.
- The listener and lock sessions are long-lived, with TCP keepalive and a user timeout derived from `ha.leaderSessionTimeout`. Use
  a direct connection, or a session pooler that passes the startup parameters of the server ([Connection poolers](install-helm.md#connection-poolers)), no transaction pooler (it breaks LISTEN/NOTIFY and the advisory lock), and no middlebox
  that keeps its own connection to PostgreSQL (it hides a dead leader). Keep idle timeouts of firewalls above the keepalive
  interval.
- The container runtime pulls the images: Compose uses `ghcr.io/myriarch/myriarch` and `postgres:17` from Docker Hub. For a registry
  mirror, see [Images and charts](air-gapped.md#images-and-charts).

## From managed hosts

A host needs no inbound rule for myriarch.

### Installed with one command from the server

This is the path for Linux and Windows hosts; collectors on Kubernetes follow below.

| From | To | Port and protocol | Purpose | Required |
|---|---|---|---|---|
| Installer | server | TCP 443, HTTPS | The plan, the installer bundle (which carries the updater), and the collector and supervisor archives | Yes |
| Installer | `tuf-repo-cdn.sigstore.dev` | TCP 443 | The Sigstore trusted root | Unless `--trusted-root` (`-TrustedRoot`) |
| Supervisor | server | TCP 443, WebSocket | OpAMP | Yes |
| Updater | server | TCP 443, WebSocket and HTTPS | OpAMP and the downloads of updates | With the updater |
| Updater | `tuf-repo-cdn.sigstore.dev` | TCP 443 | The trusted root at the first verification after each start of the service; a failure is retried | Unless the host was installed with a trusted root file (Linux `/etc/myriarch/trusted_root.json`, Windows `C:\ProgramData\Myriarch\config\trusted_root.json`) |

- The host downloads nothing from GitHub.
- Windows: put the CA of the server into `Cert:\LocalMachine\Root`. The command has no CA option.
- The first host of a platform makes each replica that serves it download about 112 MB.
- Renew the trusted root file when Sigstore rotates its keys.
- Behind a forward proxy the installer honors `HTTPS_PROXY`. The command that the server renders runs under `sudo sh -c` on Linux,
  and with sudo's default `env_reset` the variable from your shell usually does not reach the installer. Run it as root with the
  variables set, or keep `HTTPS_PROXY` and `NO_PROXY` through sudo, with the host of the server in `NO_PROXY` (curl would
  otherwise fetch the bundle from the server through the proxy).

### Installed from the release archive

This is the manual path, for example from a configuration management tool. The archive is the verified updater archive
(`myriarch-updater_<version>_linux_<arch>.tar.gz`, on Windows `myriarch-updater_<version>_windows_<arch>.zip`). Both
Linux and Windows follow the same flows; the tables use the Linux names.

#### With `--server`

`./deploy/scripts/install-linux.sh --server https://myriarch.example.com --token-file ... --site-type ... --site-id ...` (Windows
`-Server`) takes the collector and supervisor from the server and the verifier and the updater from the archive. It needs
`install.enabled` and the release tracker on the server. The host needs no GitHub and no proxy, and there is no trust on first use,
because you verified the archive.

| From | To | Port and protocol | Purpose | Required |
|---|---|---|---|---|
| Installer | server | TCP 443, HTTPS | `/api/v1/install/plan` and the artifact downloads | Yes |
| Installer | `tuf-repo-cdn.sigstore.dev` | TCP 443 | The Sigstore trusted root | Unless `--trusted-root` |
| Supervisor | server | TCP 443, WebSocket | OpAMP | Yes |
| Updater | server | TCP 443, WebSocket and HTTPS | OpAMP and the downloads of updates | With the updater |
| Updater | `tuf-repo-cdn.sigstore.dev` | TCP 443 | The trusted root, as above | Unless the host has a trusted root file |

#### Without `--server`

| From | To | Port and protocol | Purpose | Required |
|---|---|---|---|---|
| An administrator's workstation | `github.com` (the project releases) | TCP 443 | The release archive and its checks | Once per release; the archive can be transferred |
| Installer | `github.com` and its release hosts (`*.githubusercontent.com`), or the mirror of `--release-base-url` | TCP 443 | Collector and supervisor with `.sha256` files and Sigstore bundles. With `--collector-version latest` the installer also asks github.com for the newest version | Yes |
| Installer (`--with-updater`) | `github.com` (the project releases: `--updater-url`, `--updater-checksums-url`) and its release hosts, or a mirror | TCP 443 | The updater binary, `checksums.txt` and its Sigstore bundle, although the archive holds the binary | With the updater |
| Installer | `tuf-repo-cdn.sigstore.dev` | TCP 443 | The Sigstore trusted root | Unless `--trusted-root` (`-TrustedRoot`) |
| Supervisor | server (`--opamp-endpoint`) | TCP 443, WebSocket | OpAMP | Yes |
| Updater (`--with-updater`) | server | TCP 443 | OpAMP; later updates come from the server, not from GitHub | With the updater |
| Updater | `tuf-repo-cdn.sigstore.dev` | TCP 443 | The trusted root, as in the table above | Unless the host has a trusted root file |

Every re-run of the installer (a new supervisor or updater version) needs the same access again.

- The installer downloads over https only, including redirects.
- Transient failures are retried for up to 2 minutes. Behind `HTTPS_PROXY` the status of the proxy decides on Linux: 503 is
  retried, 407 is not. On Windows it decides only under PowerShell 7.5 or later; the server renders `powershell.exe` (Windows
  PowerShell 5.1), which treats a refusal like a failed connection.
- `--ca-file` covers only the server. A mirror with its own CA must be in the certificate store of the host.

### Collectors on Kubernetes

| From | To | Port and protocol | Purpose | Required |
|---|---|---|---|---|
| Supervisor container | `server.endpoint` (`wss://…/v1/opamp`) | TCP 443 | OpAMP | Yes |
| Updater container | server | TCP 443, WebSocket and HTTPS downloads | OpAMP and the downloads of updates | In container mode |
| Nodes | Registries: the updater from `ghcr.io`, the collector and supervisor from Docker Hub, or `global.imageRegistry` | TCP 443 | The images | Yes |

- In the default mode a collector version change is an image change, so the nodes pull a new image (registry rule above).
- In container mode the updater makes no TUF access. It uses the trusted-root ConfigMap, which is required while
  `containerMode.update.requireSignature` is on.
- The NetworkPolicy of the chart restricts ingress only and leaves egress open, so the egress control of the cluster must allow the
  path to the server.
- On the server, `artifacts.agentBaseUrls` lets updaters in the cluster download from the service name; `http://` entries need
  `artifacts.allowInsecureAgentBaseUrls`.

### Traffic of the collectors

Receivers and exporters are your workload. You configure them in the blueprints, and they need their own rules, for example OTLP
to `gateway.example.com:4317`. The collector inherits the environment of the supervisor (`/etc/myriarch/myriarch.env` on Linux,
`extraEnv` in the chart).

## Local connections on a host

| From | To | Port and protocol | Purpose | Required |
|---|---|---|---|---|
| Updater | the health check of the supervisor | `localhost:13134`, HTTP | Checks the supervisor after an update | With the updater |
| Updater (and the supervisor, per the base blueprint) | the `health_check` extension that the host blueprints and the fallback configuration keep on `localhost:13133` | `localhost:13133`, HTTP | Checks the collector | With the updater |
| Collector (OpAMP extension) | supervisor | loopback, port `agent.opamp_server_port` (unset: chosen by the supervisor) | Configuration and status between collector and supervisor | Yes |

- All three use loopback. They need a rule only where a host firewall filters loopback.
- Keep the `health_check` extension of host blueprints on `localhost:13133`. The `k8s-gateway` blueprint of the quickstart listens on
  `0.0.0.0:13133` for its readiness probe.
- In the collector chart the health ports 13133, 13134 and, in container mode, 13135 are open to the release namespace only.

## Load balancers and reverse proxies

- **WebSocket and paths.** Forward the WebSocket upgrade on `/v1/opamp`. Every replica serves every path, so no session affinity
  is needed.
- **Timeouts.**
  - OpAMP connections stay open permanently, with a heartbeat every 30 s.
  - The server expects the first message within 30 s and closes a WebSocket after 180 s without a message (2 × `opamp.offlineAfter`).
  - Set the idle or tunnel timeout of the proxy well above the 30 s heartbeat. The examples of the chart use 3600 s, and
    Traefik has timeouts per entry point.
  - After a change, check that a host stays connected for more than 5 minutes.
- **Live updates.** `/api/v1/events/stream` is Server-Sent Events. The server sends a comment every 15 s, a stream lasts at most
  1 h, and the server sets `X-Accel-Buffering: no`. Do not buffer the response.
- **Request size.** OpAMP messages can be up to 4 MiB (`opamp.maxMessageSize`); REST bodies up to 1 MiB. The NGINX ingress
  examples allow 16 MiB. Keep at least 4 MiB.
- **TLS at myriarchd** (Compose; `server.tls.certFile` and `keyFile`).
  - A balancer in front passes TCP.
  - myriarchd sees the address that the balancer connects from. A balancer that translates source addresses makes all hosts share
    one address for the per-address limits.
  - myriarchd does not read the PROXY protocol.
- **TLS at a proxy.**
  - Set `server.tls.terminatedUpstream: true`.
  - Set `server.trustedProxies` to the addresses that myriarchd sees the connections from: the proxy itself, not a virtual IP in
    front of it, and every hop of a chain. `X-Forwarded-For` is read from right to left.
  - Without it, every client looks like the proxy.
  - Make the plain port reachable from the proxy only.
- **Mutual TLS.** Both modes set `opamp.requireClientCert` and `server.tls.clientCaFile`. With TLS passthrough, myriarchd
  terminates TLS (`server.tls.certFile`). With a proxy, set `opamp.clientCertHeader` and list the proxy in `server.trustedProxies`
  (without it the server refuses to start). The Helm chart terminates TLS upstream, so it uses the header. With
  `opamp.requireClientCert` the server renders no install command, so hosts use the manual path.
- **Health and shutdown.** The health check of the balancer is `GET /readyz` (200 `ready`, 503 not ready). A replica that shuts down
  answers OpAMP with 503 and `Retry-After: 10`.

## An internal CA and internal services

- **The server certificate from your CA.**
  - It names the host of `server.publicUrl`. In Compose it also names `localhost`, because the health check connects to
    `https://localhost:8443` and has no option for another name.
  - `tls.crt` holds the chain and `tls-ca.crt` the CA.
- **Hosts trust that CA.**
  - Linux: `--ca-file /absolute/path`, which is the dialog field *CA file on the host (optional)*, or the system trust store of the
    host (`update-ca-trust` on RHEL-family systems, `update-ca-certificates` on Debian and Ubuntu): without `--ca-file` the
    supervisor and the updater use the system roots, and in server mode the installer's curl does too. The installer copies the file to `/etc/myriarch/ca.pem`. The
    supervisor uses it as `ca_file` and the updater as `caFile`; the updater trusts it in addition to the system roots. The
    installer does not change the trust store of the host.
  - Windows: the machine store for the installer; the manual installer has `-CaFile`, which goes into the supervisor and updater
    configuration.
  - Collector chart: `server.tls.existingSecret` or `existingConfigMap`.
- **The outbound connections of the server to internal services.** `outbound.caFile` adds your CA to the system roots for every
  outbound TLS connection. The server refuses to start if the file is missing or holds no certificate. `gitops.auth.caFile` covers
  Git only.
- **Internal addresses.**
  - Put the narrow range, or a `/32`, into `outbound.allowedCidrs`.
  - A URL with an address literal in a refused range is refused even through a proxy.
  - The errors show as `outbound_denied`, `unknown_ca` or `timeout` ([GitOps fetch errors](troubleshooting.md#gitops-fetch-errors)).
- **One name for the server.**
  - Hosts that are installed from the server get `wss://<host and port of server.publicUrl><opamp.path>`. The installer refuses a plan
    whose endpoint names another host or port than `--server`.
  - Where zones reach the server at different addresses, let DNS answer per zone (split DNS).
  - The manual path takes `--opamp-endpoint`. A different name needs a certificate that names it, and an `artifacts.agentBaseUrls`
    entry with that host and port, so that its updater downloads from it.
- **A proxy that inspects TLS.** Put its CA into `outbound.caFile` (one PEM file may hold several CAs) and into the trust store of the
  hosts; the SHA-256 and Sigstore checks are unaffected. Exclude the path from the hosts to the server from inspection, or add that
  CA to `--ca-file`.
- **Revocation.** No rule to OCSP or CRL endpoints is needed: neither the server, the updater nor the Linux installer checks
  revocation.
- **Choose a stable name.** The server sends no connection settings, so a later address change means editing `supervisor.yaml` and
  `updater.yaml` on every host.

## HTTP proxies

### The server

- `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` (also in lower case) come from the environment of the process. `ALL_PROXY` is not used.
- Only the exact host and port of the proxy are exempt from the address check, so a proxy at a private address needs no
  `outbound.allowedCidrs` entry. The proxy resolves and polices host names.
- `artifacts.proxyUrl` replaces the environment for three clients: the artifact downloads, the installer bundle download and the
  TUF client.
- Git over SSH is dialed directly, never through the proxy.
- Put internal destinations into `NO_PROXY` and their addresses into `outbound.allowedCidrs`.
- The TLS to an HTTPS proxy uses the same trust store.
- `myriarchd healthcheck` uses no proxy, so `NO_PROXY` needs no `localhost`.
- Compose: the service has no `environment` block. Add one in a `compose.override.yaml`, which Compose merges with `compose.yaml`
  by itself.
- Helm: `extraEnv`.
- To run without internet, see [Air-gapped installation](air-gapped.md).

### Hosts

- The installers honor `HTTPS_PROXY` for their downloads. Behind it, a 503 of the proxy is retried and a 407 is not (see the
  qualifications for Windows and sudo above).
- Give the supervisor and the updater a direct path to the server. A reverse proxy or a load balancer on the side of the server is
  fine.
- Variables of the collector for a proxy go into `myriarch.env` or the `extraEnv` of the chart. They also reach the process of the
  supervisor, whose OpAMP client honors `HTTPS_PROXY`. Put the host of the OpAMP endpoint (the server), and gateways that are reached
  directly, into `NO_PROXY` in the same place; otherwise the supervisor connects to the server through the proxy. The same applies
  to an installer that runs with `--server` while `HTTPS_PROXY` is set.
- The updater service gets no proxy variables (its unit has no environment file), so it reaches `tuf-repo-cdn.sigstore.dev` only
  directly, and the updater has no TUF mirror option. Behind a proxy, install with `--trusted-root` (renew it when Sigstore rotates
  its keys), or give the unit `HTTPS_PROXY` together with `NO_PROXY=<server host>` in a systemd drop-in.
- A host without direct internet needs `--trusted-root` in any case. It gets the archives from the server (`--server`, or the one
  command) or from a mirror (`--release-base-url`, `--updater-url`).

## Limits that matter for the network design

| Limit | Default | Meaning for the network | Setting |
|---|---|---|---|
| New connections per client address, checked before authentication; IPv6 per /64 | 50/s, burst 100 | Hosts behind one NAT address, or behind a proxy that is missing from `server.trustedProxies`, share one bucket. Size the limit for the largest group and the reconnect time that you accept | `opamp.connectRatePerIp` |
| Failed authentications on the install routes, per address | 30 free, then 1/s; answer 429 | A host with a wrong token behind a NAT slows the others | fixed |
| WebSocket connections per replica | 10,000 | Above it the answer is 503 with `Retry-After: 30`. Add replicas | `opamp.maxConnectionsPerReplica` |
| New authenticated connections per replica | 200/s, burst 400 | The rate of a reconnect storm after a restart of the balancer | `opamp.connectRateLimit` |
| GitHub API | 60/h without a token, per source address | Shared behind a NAT or a proxy; when it is used up, the tracker learns no new releases and the plan names only tracked releases | `releases.tokenFile` raises it to 5,000/h |
| Database connections | 20 in the pool per replica, plus up to 4 for the listener and leader-lock sessions | With the Helm chart keep 2 x replicas x (`maxConns` + 4) free, 96 for two replicas with the defaults ([Database connections](install-helm.md#database-connections)) | `database.maxConns` |
| Metrics | plain HTTP, no authentication | Allow the port from Prometheus only | `server.metricsListenAddr`, `telemetry.metrics` |
| Egress volume | about 112 MB per replica at the first host of a platform; about 25 MB of installer bundles per release and replica; cache up to 20 GiB | Size the egress of the server | `artifacts.maxCacheBytes` |
| Transfer to hosts | about 112 MB per Linux host for each installation and each collector update | Size the links to remote sites | `spec.maxConcurrent` of the rollout policy, maintenance windows |

Replicas exchange nothing directly. The balancer must reach every replica, and every replica needs the database and the same egress.
See [High availability](high-availability.md).

## The server on Kubernetes

- **TLS and trusted headers.** The chart terminates TLS at the Gateway, ingress or router, so set `config.server.trustedProxies`
  and `networkPolicy.ingress.from` as described in
  [Make the server reachable for agents](install-helm.md#make-the-server-reachable-for-agents).
- **NetworkPolicy egress.**
  - It allows DNS and TCP 5432 and 443, plus `extraPorts` and the Git SSH port, to all addresses except `exceptCidrs`
    (169.254.0.0/16) and to all namespaces.
  - Put a proxy port (3128) or an HTTPS port other than 443 (Git, IdP, mirror, executor hosts) into
    `networkPolicy.egress.extraPorts`; the SSH port of `gitops.repoUrl` is added automatically.
  - `extraRules` add rules, for example a further port to one address only. To narrow 443 and 5432 themselves, set
    `networkPolicy.egress.ports: []` and list each destination in `extraRules`; the SSH Git port still gets the broad rule.
  - The broad rule covers IPv4 only (`0.0.0.0/0`); IPv6 destinations outside the cluster need `extraRules`.
  - `outbound.allowedCidrs` still applies on top.
- **Metrics:** `networkPolicy.metrics.from`. The metrics are on their own Service `<fullname>-metrics`, which is always `ClusterIP`.
- **Service type.** A `LoadBalancer` or `NodePort` main Service needs `service.allowExternalType: true`; the render fails
  without it. Limit the sources of a `LoadBalancer` with `service.loadBalancerSourceRanges` (the chart renders it for that type only); for
  `NodePort` use the firewall of the nodes and the NetworkPolicy. Trusted proxies with `networkPolicy.enabled: false` fail the
  render unless `networkPolicy.allowTrustedProxiesWithoutPolicy: true` confirms an equivalent policy outside the chart.
- **Proxy:** `extraEnv` (`HTTPS_PROXY`, `NO_PROXY`, with the OpAMP host of the server in `NO_PROXY`). **CA:** mount it with
  `extraVolumes` and `extraVolumeMounts` and set `config.outbound.caFile`.
- **Images.** The cluster or the admin workstation and CI pull the server image `ghcr.io/myriarch/myriarch` and the OCI chart
  `oci://ghcr.io/myriarch/charts/myriarch`. For a registry mirror, see [Images and charts](air-gapped.md#images-and-charts).
- **OpenShift DNS** uses the ports 5353 and 53.

See [Make the server reachable for agents](install-helm.md#make-the-server-reachable-for-agents), the chart README
[Network policy](../../deploy/helm/myriarch/README.md#network-policy), the
[Kubernetes network policy](../security/model.md#kubernetes-network-policy) and
[The connection to the server](install-collector-helm.md#the-connection-to-the-server).

## Example: one server on a virtual machine

The example has one server on a virtual machine with the production Compose setup, a forward proxy for the internet, an internal Git
server and Linux hosts that a configuration management tool installs from the release archive.

| Name | Address | Role |
|---|---|---|
| `myriarch.example.com` | 192.0.2.10 | The VM with the production Compose setup. TLS in myriarchd, with a certificate of the internal CA that names `myriarch.example.com` and `localhost` |
| `proxy.example.com` | 192.0.2.30 | Forward proxy on TCP 3128 |
| Prometheus | 192.0.2.40 | Scrapes the metrics |
| DNS resolver | 192.0.2.53 | Name resolution |
| `git.example.com` | 203.0.113.20 | Internal Git server, with an HTTPS certificate of the internal CA |
| Hosts | 198.51.100.0/24 | Linux hosts, installed by a configuration management tool from the release archive with `--server`, `--ca-file` (optional when the internal CA is in the system trust store) and `--trusted-root` |
| Administrators | 192.0.2.128/25 | Browsers |

`myriarchd.yaml` is the shipped file (`deploy/compose/production/myriarchd.yaml`) with GitOps enabled and the `outbound` block added.
Only these two blocks change:

```yaml
gitops:
  enabled: true
  repoUrl: https://git.example.com/platform/myriarch-gitops.git
  branch: main
  path: config
  cloneDir: /var/lib/myriarchd/gitops
  auth:
    username: git-deploy-user
    tokenFile: /etc/myriarchd/secrets/git-token
  # with rule 3 (push webhook): webhookSecretFile: /etc/myriarchd/secrets/gitops-webhook-secret
outbound:
  caFile: /etc/myriarchd/secrets/internal-ca.crt   # the internal CA, for the Git server
  allowedCidrs: ["203.0.113.20/32"]                # the Git server, reached directly (NO_PROXY)
# recommended behind a shared proxy (without a token, 60 requests per hour per address): releases: {tokenFile: /etc/myriarchd/secrets/github-token}
```

The file `compose.override.yaml` sits next to `compose.yaml`:

```yaml
services:
  myriarchd:
    environment:
      HTTPS_PROXY: http://proxy.example.com:3128
      NO_PROXY: git.example.com
```

1. Put `internal-ca.crt` into `secrets/` with owner 65532 and mode 0400, like the other secrets.
2. Restart with `docker compose up -d --wait --force-recreate myriarchd`.

The Git server has an internal address, which the outbound policy refuses until `outbound.allowedCidrs` opens it; put its own
address there as a /32.

The firewall rules:

| # | From | To | Port | Purpose |
|---|---|---|---|---|
| 1 | 198.51.100.0/24 | 192.0.2.10 | TCP 443 | Installation with `--server`, OpAMP of supervisor and updater, update downloads. This also reaches the web UI and the bootstrap login |
| 2 | 192.0.2.128/25 | 192.0.2.10 | TCP 443 | Web UI and API |
| 3 | 203.0.113.20 | 192.0.2.10 | TCP 443 | Push webhook (optional) |
| 4 | 192.0.2.10 | 203.0.113.20 | TCP 443 | Git fetch |
| 5 | 192.0.2.10 | 192.0.2.30 | TCP 3128 | Everything bound for the internet |
| 6 | 192.0.2.10 | 192.0.2.53 | UDP and TCP 53 | DNS |
| 7 | 192.0.2.40 | 192.0.2.10 | TCP 9090 | Only if you publish the metrics port on an internal address. Otherwise scrape from a container on the project network (see the comment in `compose.yaml`) |
| 8 | 198.51.100.0/24 | 192.0.2.30 | TCP 3128 | Only for the mode without `--server`: collector, supervisor and updater from GitHub, at installation and at every re-run of the installer. The installer runs with `HTTPS_PROXY` in its environment |
| 9 | 198.51.100.0/24 | 192.0.2.53 | UDP and TCP 53 | DNS of the hosts, unless the resolver of the zone answers for `myriarch.example.com` |

The proxy allows TCP 443 to `api.github.com`, `raw.githubusercontent.com`, `github.com`, `*.githubusercontent.com` and
`tuf-repo-cdn.sigstore.dev`. At installation and upgrade, also allow the registries (`ghcr.io` and Docker Hub) for the Docker daemon,
which needs its own proxy setting, or use a registry mirror ([Images and charts](air-gapped.md#images-and-charts)).

Not needed:

- nothing from the server to the hosts;
- nothing to TCP 5432 from outside;
- no rule between hosts;
- no TUF access from the hosts, because of `--trusted-root` (renew the file when Sigstore rotates its keys).

The example uses `--server`, so rule 8 does not apply: the hosts need only rule 1 (and 9), because the server fetches the archives
through the proxy. Add the rules of your telemetry pipeline (see Traffic of the collectors), and once per release the machine that
fetches and verifies the release archive (`github.com` and `tuf-repo-cdn.sigstore.dev` through the proxy). Rules 1, 2 and 7 are
enforced by the zone firewall (or Docker's `DOCKER-USER` chain), not by a host firewall on the VM, because Docker publishes ports with
its own NAT rules. To publish the metrics port on an internal address, use `ports: ["192.0.2.10:9090:9090"]` in
`compose.override.yaml` and restrict it to 192.0.2.40; it has no authentication.

For the command on a host, see [step 4](../tasks/connect-a-host.md#4-install-on-linux) and add `--ca-file` (an absolute path, if the
internal CA is not in the system trust store) and `--trusted-root`.

## Check the rules

- From another zone: `curl -sSI --cacert <internal CA> https://myriarch.example.com/readyz` answers `200`. A request with
  `curl -m 5 http://myriarch.example.com:9090/metrics` fails, and so does a connection to 5432.
- On a host: `curl -sS --cacert /etc/myriarch/ca.pem https://myriarch.example.com/readyz` prints `ready`.
- To test the TUF access: run `./myriarch-updater fetch-trusted-root --out trusted_root.json` from the unpacked archive on a machine
  of the zone you test, with `HTTPS_PROXY` set if that zone uses the proxy.
- The GitOps sync state shows the reasons `outbound_denied`, `unknown_ca` and `timeout`.
- On the page Agents, the hosts stay connected for more than 5 minutes.
- The outbound settings: `docker run --rm -v "$PWD/myriarchd.yaml:/etc/myriarchd/myriarchd.yaml:ro" --entrypoint /usr/local/bin/myriarchd
  "ghcr.io/myriarch/myriarch:${MYRIARCH_VERSION}" config print --config /etc/myriarchd/myriarchd.yaml --skip-files | grep -A4 '^outbound'`
  (the Compose path installs no `myriarchd` on the host).

## Related

- [Hardening guide and production checklist](production-checklist.md)
- [Outbound connections](../security/model.md#outbound-connections) in the security model
- [Air-gapped installation and artifact mirror](air-gapped.md)
- [Connect a host](../tasks/connect-a-host.md)
- [Install with Docker Compose](install-compose.md), [Install with Helm](install-helm.md) and
  [Install the collector with Helm](install-collector-helm.md)
- [Monitoring](monitoring.md) and [Troubleshooting](troubleshooting.md)
- [Configuration reference](../reference/configuration.md)
