# Connect the GitOps repository

Use when: "connect my GitOps repository", "the server does not see my commits", "set up the push webhook", "the sync fails
with auth_failed or unknown_ca", "sync now". Role: access to the server configuration (Helm values or `myriarchd.yaml`);
`operator` for *Sync now*.

## Check first

`GET /api/v1/system/info`: `features.gitops`, `settings.gitopsSource`, `settings.gitopsBranch`,
`settings.gitopsPollInterval` and `settings.gitopsWebhookSecret` (Available from v0.4.0). `GET /api/v1/gitops/status`: `state`.

## Ask before

Changing the server configuration and restarting, *Sync now*.

## Steps

1. **Settings.** `gitops.enabled`, `gitops.repoUrl`, `gitops.branch` (default `main`), `gitops.path` (`config`),
   `gitops.auth.username` and `gitops.auth.tokenFile` with a read-only token. Helm: the key `git-token` of the Secret `myriarch-secrets`, and the values under
   `config.gitops` with `config.gitops.enabled: true`. Compose: `secrets/git-token` and the `gitops` block of
   `myriarchd.yaml`, then `docker compose up -d --wait --force-recreate myriarchd` (the server reads the file at start only). A new token needs no restart: the server reads the file on every fetch. The
   user writes the token file; the agent never sees the value.
2. **A private Git server.** Put its CA in `gitops.auth.caFile` or `outbound.caFile`, and its address in
   `outbound.allowedCidrs`.
3. **The trigger.** The server polls every `gitops.pollInterval` (60 seconds by default). The push webhook is
   `POST /api/v1/gitops/webhook` with the secret of `gitops.webhookSecretFile` (chart key `gitops-webhook-secret`). Only a push
   to the configured repository and branch syncs; other events are answered as ignored (Available from v0.4.0). *Sync now* or
   `POST /api/v1/gitops/actions/sync` syncs at once; it answers 412 while GitOps is off (Available from v0.4.0).

**The dialog (Available from v0.4.0).** *GitOps* has the button *Connect repository* (the Overview card *Get started*, step
*Connect Git*, has it too). The dialog *Connect a Git repository* takes *Repository URL* (https only, no user name or password),
*Branch* and *Path (optional)*, and for a host other than github.com or gitlab.com *Type of Git server*. It links the page for
the token and generates the Helm values (*Kubernetes (Helm)*) or the `gitops` block of `myriarchd.yaml` (*Docker Compose*), and
the commands that store the token. It sends nothing to the server and has no token field. The user runs the commands.

## Verify

`GET /api/v1/gitops/status` shows `state: ok`. `GET /api/v1/gitops/syncs` and `GET /api/v1/gitops/objects`. *GitOps*:
*Status*, *History*, *Objects*. An invalid revision is never applied; its issues name file and line.

## Recover

A failed fetch keeps the previous state and records `sync_failed` with a `reason` (Available from v0.4.0): `auth_failed`,
`access_denied`, `outbound_denied`, `unknown_ca`, `timeout`, `branch_not_found` or `repo_too_large`. A wrong `path` is
`path_not_found` (Available from v0.4.0).

## Pages

- https://myriarch.dev/docs/operations/install-helm/#connect-the-gitops-repository
- https://myriarch.dev/docs/operations/install-helm/#push-webhook
- https://myriarch.dev/docs/operations/install-compose/#connect-a-git-repository
- https://myriarch.dev/docs/concepts/gitops/#how-a-revision-is-read-and-applied
- https://myriarch.dev/docs/operations/troubleshooting/#gitops-fetch-errors
- https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops
- https://myriarch.dev/docs/reference/configuration/
