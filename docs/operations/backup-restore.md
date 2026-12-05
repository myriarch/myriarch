---
title: "Backup and restore"
weight: 60
description: "Back up and restore the PostgreSQL database and the GitOps repository."
---

This page says what to back up, what a backup contains and what to check after a restore. For the settings of the database see the
[hardening guide](production-checklist.md). It also says how to [rotate the keys that the database holds](production-checklist.md#13-rotate-the-keys-that-the-database-holds).

## What is where

| Where | What | Backup |
|---|---|---|
| PostgreSQL | All state of the server: agents, rollouts and their targets, package offers, releases, users, tokens, the audit log, the event history and the compatibility level of the schema (the tables are listed in [Architecture](../architecture.md#data-model)) | Yes |
| Git | The declarative objects: blueprints, fleets, rollout policies and allowed collector versions | The repository is its own backup; keep it where your Git server's backup keeps it |
| Artifact cache (`artifacts.dir`), per replica | Collector archives that the server downloaded and verified, and the installer bundles (about 25 MB for each release, outside `artifacts.maxCacheBytes`) | No, it is filled again on demand |
| Clone of the repository (`gitops.cloneDir`) | A working copy of the Git repository | No, it is cloned again |
| Configuration and secret files, Kubernetes Secrets | The server configuration, the database password, tokens, keys | With the platform that holds them (your Helm values and Secret management) |

## The backup contains secret material

Treat a database backup like a credential store:

- The table `kv` holds the HMAC key that signs the cookies of the OIDC login (`auth/cookie-secret`) and, when
  `auth.downloadTokenSecretFile` is not set, the HMAC key of the artifact download tokens (`auth/download-secret`). Both are created
  with 32 random bytes on first use. With `auth.downloadTokenSecretFile` set, the key is in that file and not in the database.
- Tokens are stored as hashes: `api_tokens` and `enrollment_tokens` hold the SHA-256 of the token, and `sessions` the SHA-256 of the
  session cookie. A hash cannot be used to sign in or to enroll, but `sessions` also holds the CSRF token of each session.
- `effective_configs` holds the effective configurations unredacted, as the collectors reported them (the API redacts them only
  when it shows them). They can contain credentials that a collector expanded from its environment.
- `users` and `audit_events` hold names and e-mail addresses of your operators, `sessions` the remote address and user agent of
  each session, and `audit_events` the source address of each action.

Store backups encrypted, limit who can read them, and keep them no longer than your policy for the audit log allows. If a backup is
lost, [rotate the download token key and the cookie key](production-checklist.md#13-rotate-the-keys-that-the-database-holds) and the credentials that your collector configurations expand, and revoke tokens as you
would after any exposure of the database.

## Back up

Use what your PostgreSQL platform provides: a snapshot or point-in-time backup of a managed database, or `pg_dump` for a database that
you run yourself:

```bash
pg_dump --format=custom --file=myriarch-$(date +%F).dump "$DATABASE_URL"
```

Take a backup before every [upgrade](upgrade.md). A backup of a running server is consistent, because `pg_dump` and snapshots read
one point in time; what happens on the hosts afterwards is not part of it.

## Restore

1. Stop the server: scale the Deployment to 0 (`kubectl -n myriarch scale deployment <name> --replicas=0`; find the name with
   `kubectl -n myriarch get deployments`). Two servers on one database that is being restored
   confuse each other.
2. Restore into an empty database, for example with `pg_restore --no-owner --dbname "$DATABASE_URL" myriarch-<date>.dump`.
3. Start the server again, with the same version as the backup was taken with, or a newer one: scale the Deployment back
   (`kubectl -n myriarch scale deployment <name> --replicas=<replicaCount>`) or run `helm upgrade` with your values file. A newer version applies its migrations at start (see
   [Upgrade](upgrade.md#server)). An older version than the backup can refuse to start on the restored schema; the error names
   the schema version of the database and the compatibility levels, not release versions.

Do not restore into a database that a server has written to since: the schema and the state of the rollouts would mix.

## After a restore

The restored state is the state of the time of the backup. Hosts and collectors went on after that time, and the server learns
what they did from their reports.

- **Agents** reconnect by themselves and report their state again if the enrollment token they use is in the backup or declared in
  `opamp.enrollmentTokens`. Agents whose token was created after the backup are refused (401) until you install them again with a
  new token.
- **Tokens and users** are those of the backup. Revoke again the enrollment and API tokens revoked since the backup, disable again
  the users disabled since, and replace a bootstrap sign-in token used since (delete its Secret and run `helm upgrade`). API tokens
  created since are gone.
- **Rollouts.** The rollout engine keeps its state in the database and nothing but caches between ticks, so it continues from the
  rows that it finds. Rollouts that are running, paused, waiting for approval or rolling back are processed again; finished ones
  are not (`internal/rollout/rollout.go`, `tick.go`). A rollout that was running at the time of the backup therefore continues from
  what the backup says, which can be behind what the hosts did. The leader resumes restored running
  rollouts on its first tick (`rollouts.tickInterval`, default 5 s), and no setting holds them: `rollouts.autoStart` applies only to
  new rollouts that GitOps creates. Open the page *Rollouts* as soon as the first replica is ready and compare each active rollout
  with the versions that its hosts report. Pause one that does not match and decide: resume it, or abort it. After an abort the planner does
  not offer the same goal again to the agents whose targets were cancelled; only a new target in Git or a new choice in the UI
  starts the next rollout ([Rollouts](../concepts/rollouts.md#when-do-rollouts-arise)).
- **Package offers** (`package_offers`) come back as they were at the time of the backup. The server writes them when a version
  rollout dispatches to the updaters (`internal/executor/updaterexec`). Check them together with the rollouts: an offer that
  belongs to a rollout that is no longer wanted is a reason to abort that rollout.
- **Git objects** come from the repository: the server fetches it every `gitops.pollInterval` (see
  [GitOps](../concepts/gitops.md#how-a-revision-is-read-and-applied)).

## Host-side state

The hosts need no backup. If a host is lost, install it again with the command of the dialog *Add host*; see
[Upgrade](upgrade.md#hosts).
