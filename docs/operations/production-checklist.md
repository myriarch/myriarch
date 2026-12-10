---
title: "Hardening guide and production checklist"
weight: 20
description: "Thirteen actions that harden a production installation of myriarchd, the settings the server refuses at startup, the ones to decide, and how to check them."
---

`myriarchd serve` (and the Helm chart `deploy/helm/myriarch`, which renders the same configuration) checks its
configuration at startup and refuses unsafe values. This page starts with thirteen actions for a production installation. Below
them are the tables of what is refused, the settings to decide, and how to check a configuration before you roll it out. The
reasoning behind the controls is in the [security model](../security/model.md); how people sign in is in
[Authentication](authentication.md). The production profiles are
[deploy/compose/production/myriarchd.yaml](../../deploy/compose/production/myriarchd.yaml) and
[deploy/helm/myriarch/examples/production.yaml](../../deploy/helm/myriarch/examples/production.yaml).

## Actions

Each action says why, how to check it, and whether the production profiles of the Compose files and the Helm chart already do it.
"Compose" is the production Compose setup for one host, "Helm" the production values file of the server chart. In the examples,
`myriarchd.yaml` is your configuration file; with the chart, run the checks against the rendered configuration. With Compose no `myriarchd` is installed on the host and the file
names container paths: run `docker compose exec myriarchd /usr/local/bin/myriarchd config validate --config /etc/myriarchd/myriarchd.yaml`
(and the same form for `config print`).

### 1. Serve everything over TLS

Why: sessions, enrollment tokens and the OpAMP traffic cross the network. The session cookies are `Secure`, so the server
refuses a `server.publicUrl` that is not https.
Check: `curl -sSI https://myriarch.example.com/readyz` answers `200`, and `curl -sS --tls-max 1.1 https://myriarch.example.com/readyz`
fails.
Compose: yes, `myriarchd` terminates TLS with your certificate. Helm: TLS ends at the Gateway or ingress, which you configure.

### 2. Keep enrollment tokens on

Why: a collector that can enroll without a token is accepted by anybody who reaches the endpoint. Use one token per fleet or site,
so that you can revoke one without touching the others. Pure mTLS (`opamp.requireClientCert: true`) is the only alternative.
Check: `myriarchd config print --config myriarchd.yaml --skip-files | grep -E 'requireEnrollmentToken|requireClientCert'`.
Compose and Helm: yes, `opamp.requireEnrollmentToken` stays `true`.

### 3. Keep lasting admin access, then add SSO

Why: the bootstrap administrator is the way in when the identity provider is down. Single sign-on gives day-to-day access with the
accounts and the multi-factor sign-in of your identity provider. Keep the bootstrap credential in a vault.
Check: `myriarchd config validate --config myriarchd.yaml` warns about a bootstrap admin that is the only login path or sits next
to OIDC. See [Authentication](authentication.md#1-login-paths).
Compose and Helm: the bootstrap administrator with a password hash file, no SSO. Add `auth.oidc` yourself.

### 4. Map roles deny by default

Why: with `auth.oidc.defaultRole` empty, a user that the identity provider authenticates but that no group maps to gets no access. Map the groups to the lowest role that does their work: `viewer`, `auditor`, `fleet_operator`, `operator` or `admin` ([roles](../security/model.md#roles)).
Check: `myriarchd config print --config myriarchd.yaml --skip-files | grep -E 'defaultRole|roleMapping'`; `defaultRole` stays empty.
Compose and Helm: the default is deny. You write the `roleMapping` when you enable OIDC.

### 5. Put secrets in files with mode 0400

Why: a secret in the configuration file, an environment variable or a world-readable file ends up in backups, process listings and
logs. The server reads secrets from the `*File` settings and warns about files that others can read.
Check: `find secrets -type f ! -perm 0400` in the directory of the Compose files prints nothing, and the server log after a start has no warning that a credential file is accessible to other users (`docker compose logs myriarchd`, or `kubectl logs` with the chart).
Compose: yes, mode `0400`. Helm: Kubernetes Secrets mounted with mode `0440`, readable by the pod group only.

### 6. Expose only the ports that are needed

Why: `/metrics` has no authentication, and the plain HTTP port must be reachable only from the proxy that terminates TLS.
Check: from a host outside the trusted network, `curl -m 5 http://myriarch.example.com:9090/metrics` and a connection to the
database port fail.
Compose: the database and the metrics port are not published. Helm: the NetworkPolicy of the production profile admits the namespace
of the Gateway on the plain port only, and nobody on the metrics port until you set `networkPolicy.metrics.from` to your Prometheus.
Every flow with its port: [Network flows and firewall rules](network-and-firewall.md).

### 7. Set `server.trustedProxies`

Why: without it every client looks like the proxy, so per-address rate limits, the brute-force protection and the source addresses
in the audit log count the proxy for everybody.
Check: `myriarchd config validate --config myriarchd.yaml` has no warning about empty `server.trustedProxies`.
Compose: not needed, because `myriarchd` serves TLS itself with no proxy in front; the warning about an empty `server.trustedProxies`
is expected there. Helm: yes, the chart requires it while an ingress or route is enabled; set the addresses of your Gateway.
Helm, from v0.5.0: with the NetworkPolicy off, trusted proxies fail the render unless `networkPolicy.allowTrustedProxiesWithoutPolicy` confirms an equivalent policy.

### 8. Allow only the outbound destinations that you need

Why: the server refuses loopback, private, link-local and metadata addresses for every outbound connection. List the ranges of
your Git server, mirror and identity provider in `outbound.allowedCidrs` and nothing wider, and add your CA with `outbound.caFile`.
Check: `myriarchd config print --config myriarchd.yaml --skip-files | grep -A4 '^outbound'`.
Compose and Helm: neither opens a range; the default is closed. Add what your sites need.
The destinations and their ports: [Outbound from the server](network-and-firewall.md#outbound-from-the-server).

### 9. Allow only the executor hosts that you use

Why: the webhook, AWX and `gitops-pr` executors send requests to the hosts that Git names. `executors.allowedWebhookHosts` is the
list of hosts they may reach, and each secret is bound to its hosts.
Check: `myriarchd config print --config myriarchd.yaml --skip-files | grep -A6 allowedWebhookHosts`.
Compose and Helm: the list is empty, which refuses every target. Add the hosts of the executors that you use.

### 10. Pin images by digest and keep the signature checks on

Why: a tag can move; a digest cannot. The server verifies the checksum and the Sigstore bundle of every collector download, and
production refuses to turn this off unless `artifacts.allowUnverified` is set.
Check: `helm template myriarch oci://ghcr.io/myriarch/charts/myriarch --version <version> -f myriarch-values.yaml | grep 'image:'`
shows `@sha256:` for every image, and `myriarchd config print --config myriarchd.yaml --skip-files | grep -A3 verify` shows both
checks `true`. To check a release, see [Verify releases](../security/verify-releases.md).
Compose: PostgreSQL is pinned by digest; set `MYRIARCH_VERSION` to a release and pin its digest if you want more. Helm: set
`image.digest`. Verification is on in both.

### 11. Verify the database connection

Why: `sslmode=require` encrypts but does not check who answers. Use `verify-full` (or `verify-ca`) for a database that is not on
the same host.
Check: `psql "$DATABASE_URL" -Atc 'select ssl from pg_stat_ssl where pid = pg_backend_pid()'` prints `t`, and `myriarchd config
validate` has no warning about a remote database without certificate verification.
Compose: the database is reachable only from the Compose network of the host (`sslmode=disable`); the warning about a remote database
without certificate verification is expected there. Helm: you provide the database; put `sslmode=verify-full` in the DSN of the
Secret and, for a private CA, the CA certificate next to it ([TLS with a private CA](install-helm.md#tls-with-a-private-ca)).

### 12. Back up the database and test the restore

Why: PostgreSQL holds all state except what Git holds: agents, rollouts, users, tokens and the audit log.
Check: restore the last backup into an empty database now and then, and run the steps of [Backup and restore](backup-restore.md).
`pg_restore --list myriarch-<date>.dump | head` shows that a dump is readable.
Compose and Helm: neither schedules backups. The database platform or a job of yours does.

### 13. Rotate the keys that the database holds

Why: the table `kv` holds the HMAC key of the sign-in cookies (`auth/cookie-secret`) and, unless
`auth.downloadTokenSecretFile` is set, the key of the artifact download tokens (`auth/download-secret`). A database backup contains
both ([Backup and restore](backup-restore.md#the-backup-contains-secret-material)), so rotate them when a backup or the database
was exposed, and when your policy says so.
Check: `psql "$DATABASE_URL" -c "select key, updated_at from kv where key like 'auth/%'"` shows when each key was created.
Compose and Helm: neither sets `auth.downloadTokenSecretFile`, so both keys are in the database.

To rotate:

1. Stop every replica. Replicas read both keys at start; if only some restart, they disagree on the keys.
2. Remove the stored keys: `psql "$DATABASE_URL" -c "delete from kv where key in ('auth/cookie-secret', 'auth/download-secret')"`.
   To keep the download key out of the database from now on, write at least 32 random bytes to a file (for example
   `openssl rand -base64 48`), mount it with mode `0400` and set `auth.downloadTokenSecretFile` to it before the start.
3. Start the replicas. They create the keys that are missing, and every replica uses the same ones.

The effect: download tokens that were issued before are invalid, so a download that started with an old link fails (copy the
install command again from the dialog *Add host*). A sign-in that was in progress
fails and starts again. Sessions, API tokens and enrollment tokens are stored as hashes and stay valid; revoke them separately if
they were exposed.

## Refused at startup

In production mode the server does not start when one of these holds. Each message names the setting.

| Setting | Rule |
|---|---|
| `server.publicUrl` | Required, and an https URL (session cookies are `Secure`). |
| `server.tls.terminatedUpstream` | Must be `true` when `myriarchd` serves plain HTTP (no `server.tls.certFile`). It confirms that TLS ends in front of the server and that the plain port is reachable only from there. |
| `database.dsn` or `database.dsnFile` | Required. |
| `auth` | At least one login path: `auth.oidc` or `auth.bootstrapAdmin` with `passwordHashFile` or `tokenFile`. The development login is never accepted. |
| `auth.devLogin.enabled`, `auth.cookieSecure` | The development login must be off and `cookieSecure` must stay `true`. |
| `opamp.requireEnrollmentToken` | May be `false` only together with `opamp.requireClientCert: true` (pure mTLS). |
| `opamp.enableCompression` | Refused unless `opamp.allowUnboundedCompression: true` acknowledges that decompressed messages are not bounded by `opamp.maxMessageSize`. |
| `artifacts.verify.requireChecksum`, `requireSignature` | Must stay `true` unless `artifacts.allowUnverified: true` (lab use). |
| `install.grantTtl`, `install.bundleSourceBaseUrl` | While `install.enabled` is `true` (the default): the grant lifetime must be positive and at most `artifacts.downloadTokenTtl`, and the bundle source an https URL without credentials, query or fragment (an empty value is refused too: leave the setting out for the default). A configuration that sets `artifacts.downloadTokenTtl` below one hour and leaves `install.grantTtl` out gets that shorter lifetime as the default; a value that you set is checked as written. Available from v0.2.0. |
| URLs | `artifacts.sourceBaseUrl`, `releases.githubApiUrl`, `releases.rawBaseUrl` and notification URLs must be https. `gitops.repoUrl` must be https or ssh; `dir:` and local paths are for development only, and the Git URL must not carry inline credentials (use `gitops.auth.tokenFile` or an SSH key). |
| `notifications.channels[]` | A channel of type `webhook` needs `secretFile` (at least 32 bytes). |

## Settings to decide

| Setting | Meaning |
|---|---|
| `server.tls.terminatedUpstream: true` | The ingress or load balancer terminates TLS 1.2 or newer, and only trusted networks reach the plain port. With the Helm chart these are the sources of its NetworkPolicy and, by default, every pod of the release namespace (`networkPolicy.ingress.allowSameNamespace`). Alternatively set `server.tls.certFile` and `keyFile` and let `myriarchd` terminate TLS. |
| `server.trustedProxies` | CIDRs of the ingress or gateway pods, whose `X-Forwarded-*` headers are honored. Without them every client looks like the proxy: per-address rate limits, audit source addresses and the brute-force protection then count the proxy address for everyone. The Helm chart requires it while an ingress is enabled. Production refuses ranges that cover every address (`0.0.0.0/0`, `::/0`); a range shorter than /8 (IPv4) or /32 (IPv6) is a warning, and is refused while `opamp.clientCertHeader` is set. |
| `server.metricsListenAddr` | Default `:9090` serves `/metrics` (and `/healthz`) on a separate port without authentication. Restrict it by network (the chart's NetworkPolicy does). An empty value serves `/metrics` on the main listener, which an ingress usually exposes; production logs a warning, so block `/metrics` at the ingress then. |
| `auth.oidc.roleMapping` | Maps groups or roles of the identity provider to `admin`, `operator`, `fleetOperator`, `auditor` and `viewer` (`fleetOperator` and `auditor` from v0.5.0). **Deny by default**: users without a mapped group get no access, and `auth.oidc.defaultRole` stays empty. |
| `auth.oidc.clientSecretFile` **or** `clientCertificateFile` + `clientKeyFile` | Client authentication at the token endpoint: a secret, or a certificate (`private_key_jwt`, RSA key in PKCS#1 or PKCS#8 form). Exactly one of the two. |
| `auth.sessionTtl`, `auth.sessionMaxAge` | Idle timeout (default 2 h, sliding) and absolute session lifetime (default 12 h). |
| `auth.apiTokenMaxTtl` | Maximum lifetime of API tokens (default 90 days). Removing a user at the identity provider does not end the API tokens of that user; disable the user in myriarch for that ([Authentication](authentication.md#offboarding-a-user)). `0` means unlimited and logs a warning. |
| `auth.bootstrapAdmin` | The break-glass administrator. Keep it for emergencies with the credential in a vault, or turn it off after single sign-on works; with OIDC enabled it is off unless `keepWithOidc: true`. |
| `auth.downloadTokenSecretFile` | A fixed HMAC key (32 or more random bytes) for artifact download tokens. By default one is generated and stored in the database. `artifacts.downloadTokenTtl` (default 24 h, must be positive in production) limits their age. |
| `opamp.requireEnrollmentToken`, `opamp.requireClientCert` | By default every agent needs an enrollment token. Client certificates (mTLS) need `server.tls.clientCaFile`, and either `server.tls.certFile` or `opamp.clientCertHeader` from a trusted proxy. |
| `opamp.autoRebindOnTokenRotation` | Default `false`: an agent whose bound token was revoked needs `POST /api/v1/agents/{id}/actions/reenroll`. `true` lets it move to a valid new token itself (audit event `agent.rebind`). |
| `executors.allowedWebhookHosts` | Permitted webhook and AWX targets. An empty list refuses every target (fail closed, in every mode) and does not block startup. Secrets reach executors only through `MYRIARCH_EXEC_*` environment variables, `executors.secretDir` or `executors.secrets`, and each secret must be bound to its destination hosts (`executors.secretEnvHosts`, `executors.secretFileHosts`, or `allowedHosts` in `executors.secrets`). |
| `outbound.allowedCidrs` | Opens internal destinations (Git server, AWX, mirror, identity provider) for outbound connections. Loopback, private ranges, link-local and cloud metadata addresses, and unique-local addresses are blocked otherwise. |
| `outbound.caFile` | A PEM file with **additional** trusted CAs, for **all** outbound TLS connections: OIDC, Git, GitHub, the artifact mirror, TUF, executors and notifications. The server does not start if the file is missing or holds no certificate. Proxies come from the environment of the process: `HTTPS_PROXY`, `NO_PROXY`. |
| `artifacts.sourceBaseUrl`, `artifacts.sourceAuth` | An internal mirror of the release downloads (layout `<base>/<tag>/<asset>`) and its credentials: `tokenFile` (bearer) or `username` + `passwordFile` (basic). Credentials go only to the origin (scheme, host, port) of `sourceBaseUrl`, never to redirect targets on other hosts, and the files are re-read when they change. `artifacts.allowedRedirectHosts` lists the hosts a mirror may redirect to; a non-empty list replaces the GitHub asset hosts (see [Air-gapped installation](air-gapped.md#artifact-mirror)). |
| `artifacts.verify.tufRepositoryUrl`, `artifacts.verify.trustedRootFile` | The Sigstore trust base behind a proxy. The default is `tuf-repo-cdn.sigstore.dev` over the proxy. Use a 1:1 TUF mirror (https; do not cache `timestamp.json` for long) or, as a fallback, a fixed `trusted_root.json`. |
| `artifacts.agentBaseUrls` | Base URLs that updaters download from, chosen per updater by host and port. `http://` entries need `artifacts.allowInsecureAgentBaseUrls: true` and belong only to cluster-internal services. |
| `install.enabled`, `install.grantTtl`, `install.platforms` | *Available from v0.2.0.* The installation of hosts from the server (the plan for a host, the install grants for its downloads, the installer bundles and the commands that the web UI renders, [Server behaviour](../design/opamp-server.md#installation-from-the-server)) is on by default. Set `install.enabled: false` where hosts are installed on the manual path only: the routes then answer 404 and the server fetches no bundle. `install.grantTtl` (default 1 h, or `artifacts.downloadTokenTtl` when you left the setting out and that is shorter) is the lifetime of the grants of a plan, `install.platforms` lists the platforms. The routes need an enrollment token whatever `opamp.requireEnrollmentToken` says, and the plan names only releases that the release tracker knows (`releases.enabled`). |
| `install.bundleSourceBaseUrl` | *Available from v0.2.0.* Where every replica of a server that runs a release fetches the installer bundle of its release (the updater archive with the installer scripts), shortly after the start: the GitHub releases of the project by default, an internal mirror with the layout `<base>/v<version>/<asset>` (with `checksums.txt`, `checksums.txt.sigstore.json` and the `myriarch-updater_<version>_<os>_<arch>` archives of the release) in an air gap. It is read without credentials, through the outbound policy, `artifacts.proxyUrl` and `artifacts.allowedRedirectHosts`, and what it delivers is used only after the signature of `checksums.txt` was verified against the release workflow of the project (the trust of `artifacts.verify`). The bundles take about 25 MB of `artifacts.dir` for each release and replica. A server that cannot reach the source logs a warning, shows the bundles as `failed` and cannot give the commands until it can. A build from a Git checkout has no bundle. |
| `notifications.channels[].secretFile` | HMAC key (at least 32 bytes) for webhook channels. Receivers check the timestamp and drop repeated `X-Myriarch-Delivery` values. |
| `gitops.auth`, `gitops.webhookSecretFile` | Read-only credentials for the repository (token, or SSH key plus known hosts) and the shared secret for `POST /api/v1/gitops/webhook`. |
| `database.dsnFile` | The connection string with `sslmode=verify-full` (or `verify-ca`): `require` encrypts but does not verify the server, and production warns about a remote database without verification. A direct connection, or a pooler in session mode that passes the startup parameters of the server, never one in transaction mode ([Connection poolers](install-helm.md#connection-poolers)). |
| `artifacts.dir`, `gitops.cloneDir` | Directories that only the server account can write. Empty values use fixed names in the temporary directory, which production reports as a warning. |
| Certificates | The TLS certificate, key and client CA of `myriarchd` are read at start: rotate them with a (rolling) restart. |

The defaults are restrictive on purpose: WebSocket compression off, `opamp.maxMessageSize` 4 MiB, download tokens valid for
24 hours, checksum and Sigstore verification on. Secret files should be readable by the server account only (mode `0400`
or `0440`); the server logs a warning at start for every secret file that others can read (see
[Authentication](authentication.md)).

At start `myriarchd` logs a warning for every setting that weakens a control: a non-empty `auth.oidc.defaultRole`,
provider-specific OIDC hints (see [Authentication](authentication.md)), the bootstrap admin as the only login path or next
to OIDC, expired declarative enrollment tokens, enabled compression, empty `server.trustedProxies`, disabled artifact
verification, plain `http://` entries in `artifacts.agentBaseUrls`, and mirror credentials combined with the public GitHub
URL, the installation from the server with the release tracker off, a metrics endpoint on the main listener, a database connection to a remote host without certificate verification,
the default cache and clone directories, secrets set as literal values in the configuration file, credentials in
`artifacts.proxyUrl` and an unlimited `auth.apiTokenMaxTtl`. `myriarchd config validate` prints the same warnings.

## Check a configuration without starting the server

```bash
myriarchd config validate --config myriarchd.yaml                 # also reads the files it refers to (secrets, CA, certificates)
myriarchd config validate --config myriarchd.yaml --skip-files    # without files: for CI and `helm template`, where secrets are absent
myriarchd config print    --config myriarchd.yaml --skip-files    # the effective configuration, secrets redacted
```

The command loads the configuration exactly like `myriarchd serve`: defaults, the YAML file (unknown keys are errors),
`${VAR}` expansion and `MYRIARCH_*` environment overrides. It runs every check that `serve` makes before it touches the
database or the network. Nothing is started and no connection is made. On success it prints `OK: <file> is valid` and one
`WARNING: <text>` line per warning on standard output; each problem is a line `ERROR: <path>: <message>` on standard error.
`config print` shows the effective configuration as YAML, with the DSN, client secrets, webhook secrets, notification URLs
and development passwords replaced by `<redacted>`; it validates first. The [server configuration](../reference/configuration.md)
reference lists every key with its type, default and effect.

Exit codes: `0` valid (warnings are allowed), `1` invalid (YAML syntax, an unknown key, a failed check), `2` wrong usage (no
`--config`, a file that cannot be read, an unknown option). An example:

```text
$ myriarchd config validate --config deploy/compose/production/myriarchd.yaml --skip-files
OK: deploy/compose/production/myriarchd.yaml is valid
WARNING: auth.bootstrapAdmin is the only login path: configure single sign-on (auth.oidc) and disable the bootstrap admin after the initial setup
WARNING: server.trustedProxies is empty: behind an ingress all agents and users share the address of the proxy (per-IP rate limits, audit source addresses)
$ myriarchd config validate --config broken.yaml --skip-files
ERROR: auth: no login path is configured for serve mode: enable auth.oidc (single sign-on) or auth.bootstrapAdmin with passwordHashFile or tokenFile (break-glass administrator); the dev login exists only in "myriarchd dev"
```

Without `--skip-files`, file and certificate problems appear as errors; they disappear when the secrets are mounted. Use
`--skip-files` in CI. The options are in the [`myriarchd config validate` reference](../reference/cli/myriarchd_config_validate.md);
the other commands are in the [`myriarchd` reference](../reference/cli/myriarchd.md) and the server start in the
[`myriarchd serve` reference](../reference/cli/myriarchd_serve.md).

For Kubernetes, the settings above are values of the Helm chart; see [deploy/helm/myriarch/README.md](../../deploy/helm/myriarch/README.md)
and the troubleshooting page for symptoms: [Troubleshooting](troubleshooting.md).
