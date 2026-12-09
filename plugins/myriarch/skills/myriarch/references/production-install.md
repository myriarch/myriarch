# Install for production and keep access

Use when: "install myriarch for production", "Docker Compose on a server", "Helm in production", "the one-time token is used
up", "I lost the admin login", "create an API token for CI", "set up SSO", "harden the installation", "which firewall rules",
"who can do what".
Role: the user runs the commands on the server or the cluster and creates every secret; `admin` for users and API tokens.
Compose is Available from v0.4.0.

## Check first

The release tag (SKILL.md: the newest release that is not a pre-release); the path (Compose: one Linux host with Docker;
Helm: a cluster); a DNS name and a certificate that names it; for Helm PostgreSQL 15 or newer, a database that the role of
the DSN owns, enough free connections and the DSN; a read-only Git token
([connect-git.md](connect-git.md)); the network paths (hosts to the server on TCP 443, the port of `server.publicUrl`; the server
to PostgreSQL, DNS, Git, GitHub or a mirror, and `tuf-repo-cdn.sigstore.dev`):
https://myriarch.dev/docs/operations/network-and-firewall/.

## Ask before

Every command on the server or the cluster; creating or revoking a token; changing a role or disabling a user; enabling OIDC (a
wrong mapping locks users out). The agent never runs a read of a secret value: the user does that in their own terminal.

## Steps

1. **Compose** (Available from v0.4.0): https://myriarch.dev/docs/operations/install-compose/. The secrets are files in
   `secrets/`, owner 65532, mode 0400. The admin password goes in as a bcrypt hash from `myriarchd auth hash-password`.
   `tls-ca.crt` is needed by the health check. `MYRIARCH_VERSION` has no default. Check with
   `config validate` through the image, as the page shows, then `docker compose up -d`, then sign in as `admin`.
   The user creates every secret; the agent never sees a value. Optional: `secrets/github-token` (`releases.tokenFile`, a
   token that reads public repositories) against GitHub's limit of 60 requests an hour for a shared address.
2. **Helm**: install the signed OCI chart. The production profile is `deploy/helm/myriarch/examples/production.yaml`
   (Available from v0.4.0). It expects the Secrets `myriarch-secrets` and `myriarch-bootstrap-admin` (key `password-hash`),
   which the user creates before the upgrade. Make the server reachable for agents. Check before deploying with `helm lint`,
   `helm template` and `config validate --config` on the `myriarchd.yaml` that `helm template` renders (the page shows the
   `yq` step). With the production profile prefer `tests.enabled: false` (or `helm template --skip-tests` for tools that render the chart) and check `/readyz` behind the
   Gateway. A NetworkPolicy rule for the test pod is a trade-off that the user accepts: it admits every pod with the test
   labels to the server port ([chart README](https://github.com/myriarch/myriarch/blob/main/deploy/helm/myriarch/README.md#network-access-of-the-test)).
   Optional: the Secret key `github-token` and `config.releases.tokenFile: /etc/myriarchd/secrets/github-token`, for the release tracker behind a shared address (limit 60 requests an hour).
   The chart serves metrics on the ClusterIP Service `<fullname>-metrics`; a LoadBalancer or NodePort Service needs `service.allowExternalType`, and trusted proxies with the NetworkPolicy off need `networkPolicy.allowTrustedProxiesWithoutPolicy` (Available from v0.5.0).
3. **Keep access.** With the minimal values the first sign-in uses the one-time token in the Secret `myriarch-bootstrap`; it
   works for one sign-in. With the production profile the admin signs in with the password whose hash is in
   `myriarch-bootstrap-admin`. The user reads the token in their own terminal; the agent never runs the read of
   `myriarch-bootstrap` or of any other Secret value. Then put a bcrypt hash in `bootstrapAdmin.existingSecret` with
   `passwordHashKey`. In the UI: *Get started* > *Keep access* (Available from
   v0.4.0). Then enable OIDC with an empty `defaultRole` (deny by default). `keepWithOidc` keeps the break-glass account.
4. **Users.** *Settings* > *Users & roles*. Roles: `viewer`, `auditor`, `fleet_operator`, `operator`, `admin` (the last three
   include the one before; the two new ones are Available from v0.5.0). `auth.oidc.roleMapping` has the keys `auditor` and
   `fleetOperator`: add them and assign the roles only after every replica runs v0.5.0. API: `GET /api/v1/users` and `PATCH /api/v1/users/<id>` with `{"role":"operator"}`
   or `{"disabled":true}`. Disabling a user ends its sessions and revokes its API tokens.
5. **API tokens.** The user creates them: *Settings* > *Tokens* > *API tokens* > *Create token* (*Create API token*),
   *Token created*, *I have saved the token*. `POST /api/v1/tokens` with `{"name":"ci-readonly","role":"viewer"}` returns the
   secret once. The user runs it in their own shell, or the agent runs it only when the answer goes straight into a file
   (`umask 077; ... | jq -r .secret > <file>`) that it never prints or reads back. The role is never above the creator's
   (403). `expiresAt` is optional: without it the token lives `auth.apiTokenMaxTtl`, 90 days by default; a later date answers
   422 `expiry_too_long`. The user keeps the token in an environment variable, and calls send it with `curl -K -` (SKILL.md).
   Check with `GET /api/v1/auth/me`; list with `GET /api/v1/tokens`; revoke with *Revoke* or `DELETE /api/v1/tokens/<id>`.
6. **Harden.** Follow the thirteen actions of the production checklist, what the server refuses at startup, and the check
   without a start (Pages). Derive the firewall, proxy and CA settings from the network page (Pages).

## Verify

The container is healthy. `/readyz` answers `ready`. `GET /api/v1/system/info` shows `version` and
`features`. *Settings* > *System*, *Effective settings*.

## Recover

A lost one-time token (minimal values only; the user reads the new one in their own terminal): delete the Secret and run
`helm upgrade` again. With the production profile the user sets a new hash in `myriarch-bootstrap-admin`. A leaked token: revoke it at once. Refused at
startup: the log names the setting, and `config validate` finds it without a start.

## Never

Development mode, its logins or `--allow-nonlocal`; `helm upgrade --reuse-values`; weakening a control to make a start
succeed (`artifacts.allowUnverified`, the installer's `--insecure`, `opamp.requireEnrollmentToken: false` without client
certificates, `opamp.requireClientCert` off to get install commands); a token secret in the chat, in a command line or in a
file that the agent prints.

## Pages

- https://myriarch.dev/docs/operations/install-compose/#create-the-secrets
- https://myriarch.dev/docs/operations/install-helm/#prepare-the-database
- https://myriarch.dev/docs/operations/install-helm/#install-the-signed-oci-chart
- https://myriarch.dev/docs/operations/install-helm/#make-the-server-reachable-for-agents
- https://myriarch.dev/docs/operations/install-helm/#sign-in
- https://myriarch.dev/docs/operations/install-helm/#check-before-you-deploy
- https://myriarch.dev/docs/operations/install-helm/#test-the-installation
- https://myriarch.dev/docs/operations/authentication/#2-bootstrap-admin
- https://myriarch.dev/docs/operations/authentication/#3-oidc-reference
- https://myriarch.dev/docs/operations/authentication/#offboarding-a-user
- https://myriarch.dev/docs/operations/production-checklist/#actions
- https://myriarch.dev/docs/operations/production-checklist/#refused-at-startup
- https://myriarch.dev/docs/operations/production-checklist/#check-a-configuration-without-starting-the-server
- https://myriarch.dev/docs/operations/network-and-firewall/#example-one-server-on-a-virtual-machine
- https://myriarch.dev/docs/getting-started/local-dev/#safety-rails
