---
name: myriarch
description: Guides users of Myriarch, the open-source OpAMP server and GitOps fleet manager for OpenTelemetry Collectors, from a first local trial to day-2 operations. Use when the user mentions myriarch, myriarchd, myrctl, myriarch-updater or myriarch-sim, or wants to try an OpAMP server locally (Docker Compose, kind or from source), install it for production with Docker Compose or Helm and keep admin access, connect a GitOps repository, write or validate fleets, blueprints and rollout policies, enroll Linux or Windows hosts, update collectors to a new version within the versions that Git allows, approve, pause, retry or roll back rollouts, find hosts and compare their configuration, read the audit log, upgrade, back up or monitor the server, or troubleshoot an installation. Not for changing the Myriarch source code; contributors follow AGENTS.md in the repository.
license: Apache-2.0
---

# Myriarch

## What Myriarch is

Myriarch manages fleets of OpenTelemetry Collectors over OpAMP. It ships four binaries: `myriarchd` (server with OpAMP
endpoint, REST API, web UI, GitOps syncer and rollout engine), `myrctl` (validates and renders GitOps repositories),
`myriarch-updater` (host agent for collector binary updates) and `myriarch-sim` (load simulator). Git sets the frame
(blueprints, fleets, rollout policies, allowed collector versions); the web UI and the API choose within it, and every
state-changing action is audited. The upstream OpAMP Supervisor cannot replace the collector binary, so version updates go
through executors (the updater, a webhook, AWX, `gitops-pr` or `manual`; see https://myriarch.dev/docs/concepts/executors/).
The status is alpha. The start page for a real installation is https://myriarch.dev/docs/getting-started/first-host/ (see "Choose a
starting path"); the documentation has a user manual (https://myriarch.dev/docs/tasks/) and an administrator manual
(https://myriarch.dev/docs/operations/). https://myriarch.dev/llms.txt is the index of the main pages and https://myriarch.dev/sitemap.xml
lists every page: fetch them before you guess a URL.

## Rules for the agent

- Ask before every change, and say what it changes and how many hosts it touches: containers, clusters, services,
  installers and data; a version choice or clearing it; every rollout action; restarting or resyncing an agent; a sync, a
  prefetch or a test notification; creating or revoking a token; forgetting or re-enrolling an agent; a Git change that
  moves hosts to another fleet; an upgrade or a restore.
- Never act on a production server or real hosts without explicit confirmation. Never push to a Git server without asking.
- Development mode and its well-known logins are only for a local trial on loopback: never add `--allow-nonlocal` yourself, and never publish a
  port beyond 127.0.0.1. The Compose quickstart sets the flag inside the container and publishes its port on 127.0.0.1 only.
- Never ask for a secret in chat. Give the user a command that reads it without echo into a file with mode 0600 or into a
  Kubernetes Secret, and use `*File` settings, `${env:NAME}` or `${file:...}`. If a secret is pasted anyway, use it only for
  that step and recommend rotating it.
- No secrets in Git, command-line arguments, URLs or logs (`MYRIARCH_ENROLLMENT_TOKEN` rather than `--token`). A call that
  returns a secret (`POST /api/v1/tokens`, `POST /api/v1/enrollment-tokens`) is the user's, in the UI or their own shell;
  run it only when the answer goes straight into a file (`umask 077; ... | jq -r .secret > <file>`), never print that file.
- Verify release files with cosign before you run them, and pin images by digest.
- Never weaken a control to get past an error: no `--insecure`, no skipped verification, no `artifacts.allowUnverified`, no
  `opamp.requireEnrollmentToken: false` without mTLS, never `opamp.requireClientCert` off to get install commands.
- Use neutral example values: `example.com` and `.test` hosts, the fleets `linux-hosts`, `windows-hosts` and `k8s-gateway`.
- Check the server version first (`myriarchd version`, or `GET /api/v1/system/info`) and respect the notes "Available from
  vX.Y.Z" in the documentation.
- Report security problems only through the private reporting that
  https://github.com/myriarch/myriarch/blob/main/SECURITY.md describes, never in a public issue.

## Task guides

Load the guide of a task before you act. Each names the role, the checks, what to ask first, how to verify and recover.

| Task | Guide |
|---|---|
| Update collectors to a newly approved version: release, frame in Git, choice in the UI, waves, cleanup | [references/version-update.md](references/version-update.md) |
| Watch, approve, pause, resume, retry, roll back or abort a rollout | [references/operate-rollouts.md](references/operate-rollouts.md) |
| Plan rollout policies: canary waves, approvals, failure thresholds, maintenance windows | [references/rollout-policies.md](references/rollout-policies.md) |
| Install for production with Docker Compose or Helm, keep admin access, API tokens, hardening, firewall rules | [references/production-install.md](references/production-install.md) |
| Connect the GitOps repository, the push webhook and sync errors | [references/connect-git.md](references/connect-git.md) |
| Enrollment tokens, adding hosts, the fleet a host joins, moving, fixing and removing hosts | [references/hosts-and-agents.md](references/hosts-and-agents.md) |
| Upgrade, back up, restore and monitor the server; notifications | [references/upgrade-backup-monitor.md](references/upgrade-backup-monitor.md) |
| Find hosts, compare a host's configuration, render a preview, read events, health and the audit log | [references/find-and-inspect.md](references/find-and-inspect.md) |

## Roles and API access

| Role | Can do (each role includes the one before it) |
|---|---|
| `viewer` | Read everything but users, tokens and the audit log; save filters; render install commands; check which fleet a host joins |
| `operator` | Rollout actions; choose or clear a version; sync GitOps; check and acknowledge releases; prefetch and delete artifacts; test notifications; read the audit log; restart, resync and forget agents |
| `admin` | API tokens; enrollment tokens and re-enrolling agents; users and roles |

In development mode, sign in with `POST /api/v1/auth/dev-login` and send the CSRF header on changes
(https://myriarch.dev/docs/getting-started/local-dev/#call-the-rest-api). Elsewhere use an API token (prefix `myra_`,
*Settings* > *Tokens* > *API tokens*) that the user keeps in an environment variable; it needs no CSRF header. Keep it out
of argv: `printf 'header = "Authorization: Bearer %s"\n' "$MYRIARCH_API_TOKEN" | curl -sS -K - https://<server>/api/v1/auth/me` (never with `-v`, `--trace` or `--trace-ascii`, which print the header; read the response body for errors).
Every state-changing action is audited: *Audit log*, or `GET /api/v1/audit?targetType=fleet&targetId=<fleet>`.

## Choose a starting path

| Path | Choose it when | Details |
|---|---|---|
| Docker Compose (to try it) | The user wants to try Myriarch and only Docker, curl and a POSIX shell are available | https://myriarch.dev/docs/getting-started/docker-compose/ |
| kind quickstart | Docker with at least 6 GiB of memory and 4 CPUs for its VM, and Go | https://myriarch.dev/docs/getting-started/kubernetes-kind/ |
| From source | Go, Node.js and pnpm are available, or the user writes fleets | https://myriarch.dev/docs/getting-started/local-dev/ |
| First host in 15 minutes (start page, production) | Production on one Linux host with Docker and systemd, a DNS name and a Git repository, about 15 minutes (Available from v0.4.0) | https://myriarch.dev/docs/getting-started/first-host/ |
| Production on one host | A Linux server with Docker, no Kubernetes (Available from v0.4.0) | https://myriarch.dev/docs/operations/install-compose/ |
| Production on Kubernetes | A cluster and Helm | https://myriarch.dev/docs/operations/install-helm/ |

For production, load [references/production-install.md](references/production-install.md) and follow these pages with the user. Read the newest release that is not a
pre-release from https://github.com/myriarch/myriarch/releases/latest and use its tag as `TAG` below, unless the user
wants a release candidate; do not use a tag from memory.

### Docker Compose

```bash
TAG=<newest release tag>
curl -fsSLO "https://raw.githubusercontent.com/myriarch/myriarch/${TAG}/deploy/compose/quickstart.yaml"
QUICKSTART_IMAGE=ghcr.io/myriarch/myriarch@sha256:<digest> docker compose -f quickstart.yaml up -d
docker compose -f quickstart.yaml logs --tail 50 myriarchd
```

The server runs in development mode with a PostgreSQL container and 200 simulated collectors, on http://localhost:8080
(published on 127.0.0.1 only). The page lists the development logins. Take the digest of the image as
https://myriarch.dev/docs/security/verify-releases/#verify-the-container-images describes. Do not use `logs -f`; it never
returns. Works when `curl localhost:8080/readyz` answers `ready` and the Fleets page shows `linux-hosts`, `windows-hosts` and
`k8s-gateway` with agents. Clean up with `docker compose -f quickstart.yaml down`; `down -v` also deletes the volumes
`pgdata` and `myriarchd-data`, so ask first.

### kind quickstart

```bash
git clone --depth 1 --branch "${TAG}" https://github.com/myriarch/myriarch.git
cd myriarch
KIND_SYSTEM_TOOLS=1 make kind-quickstart
KIND_SYSTEM_TOOLS=1 make kind-quickstart-smoke
```

`KIND_SYSTEM_TOOLS=1` uses `kind`, `kubectl` and `helm` from the `PATH`; without it the script builds pinned versions
(needs Go and make). It creates the kind cluster `myriarch` with its own kubeconfig in `.cache/kind` and uses the ports
5001 and 8080. The first target takes about ten minutes (run it in the background and
poll its output); the smoke target checks that nodes and pods are ready. The page shows how the user signs in with the
one-time bootstrap token from the Secret `myriarch-bootstrap`: the user reads it in a terminal and it never goes into the
chat. Clean up with `make kind-down ALL=1` (deletes the cluster, the registry and `.cache/kind`); ask first.

### From source

```bash
git clone --depth 1 --branch "${TAG}" https://github.com/myriarch/myriarch.git
cd myriarch
make web-build && make build
make dev &                            # myriarchd in development mode on http://localhost:8080; keep it in the background
ulimit -n 65536 && make sim &         # 1,000 simulated collectors, also in the background
```

The first start downloads the embedded PostgreSQL once. Ports: 8080 and 54329 (PostgreSQL). Works when
`curl localhost:8080/readyz` answers `ready` and the example fleets appear. Stop both background jobs with `kill`; all state is in `.dev/`, and
`rm -rf .dev` resets it (ask first). To work on a copy of the example repository, run
`bin/myriarchd dev --gitops-dir <copy> --data-dir .dev` after `cp -R examples/quickstart <copy>`.

## Start a GitOps repository

1. Take `gitops-template/` from the checkout of the release tag. Create an empty repository on the user's Git server
   (default branch `main`) and copy the contents of the directory into its root: `cp -R gitops-template/. <repo>/`. Its
   README explains the variables of the GitLab pipeline that it contains.
2. `config/` is the `gitops.path` of the server. Any other YAML file below it makes the whole state invalid, so CI files and
   the component list stay in the root.
3. Get `myrctl`: the archive `myrctl_<version>_<os>_<arch>` of the release, verified as described under "Verify releases",
   or `bin/myrctl` from `make build`.
4. Validate and render from the root of the repository:

   ```bash
   myrctl validate --strict --components ci/<component list>.json config
   myrctl render --dir config --sample <sample agent name>
   ```

   Exit codes: 0 valid, 1 validation errors (`--strict` makes warnings errors), 2 usage or internal error. The component list
   belongs to the collector version; the template has one in `ci/`. Reference:
   https://myriarch.dev/docs/tasks/validate-a-gitops-repository/.
5. Connect the server and set up the sync: load [references/connect-git.md](references/connect-git.md).

## Write fleets, blueprints and rollout policies

Load [references/gitops-files.md](references/gitops-files.md) first, and [references/rollout-policies.md](references/rollout-policies.md) for policies. Then:

1. Start from the closest file in `gitops-template/config` (or `examples/quickstart` for the demo setup).
2. Add one sample agent in `samples/agents/` for every kind of host, so that every fleet is rendered.
3. From the root of the repository, run `myrctl validate --strict --components ci/<component list>.json config` and
   `myrctl render --dir config --sample <name>` for each fleet. For a copy of `examples/quickstart` (objects in its root,
   no `ci/`), run them from the myriarch checkout with `--components examples/sim/components-otelcol-contrib-<version>.json`
   and the copy as directory. Show the user the rendered difference: render each fleet before and after the change and compare the two
   outputs (`git diff` shows only the source change). An equal hash before and after
   (`myrctl render --dir config --sample <name> -o json | jq -r .hash`) means that no rollout follows for hosts like that sample; a change of Inventory entries or attributes that the sample does not match can still start one.
4. Open a merge request; merging it starts one rollout per affected fleet. Never change the configuration and the collector
   version in one merge request. Reference: https://myriarch.dev/docs/reference/gitops-schema/ and
   https://myriarch.dev/docs/concepts/gitops/.

## Connect hosts or simulate a fleet

- **Linux and Windows hosts.** Load [references/hosts-and-agents.md](references/hosts-and-agents.md): enrollment tokens, *Add host*, the fleet a
  host joins, and fixing or removing hosts. The manual, verified path: https://myriarch.dev/docs/tasks/connect-a-host/.
- **Kubernetes.** The Helm chart `myriarch-collector` runs a gateway or a node agent:
  https://myriarch.dev/docs/operations/install-collector-helm/.
- **Support levels.** Check https://myriarch.dev/docs/operations/tested-platforms/ for the release in use: at the time of
  writing Linux with systemd is beta and Windows is experimental.
- **Simulation.** `make sim` (from source) or `myriarch-sim run --profile examples/sim/mixed-fleet.yaml --server ws://localhost:8080/v1/opamp --agents 50`. A server
  that requires enrollment tokens needs the token in the environment variable `MYRIARCH_ENROLLMENT_TOKEN`, never in
  `--token`. Details: https://myriarch.dev/docs/tasks/simulate-a-fleet/.

## Verify releases

Verify `checksums.txt` with cosign and its Sigstore bundle, check every file against it, and pin container images by
digest. The commands and the signing identity are on https://myriarch.dev/docs/security/verify-releases/.

## Troubleshoot

First steps, in this order:

1. Read the log of `myriarchd` and `myriarchd version`.
2. `curl localhost:8080/readyz` (adjust the address): `ready`, or 503 `not ready` (the cause is in the log).
3. `GET /api/v1/gitops/status`, and `myrctl validate --strict` on the repository.
4. The page of the agent or rollout in the UI ([references/find-and-inspect.md](references/find-and-inspect.md)).
5. The table below, then https://myriarch.dev/docs/operations/troubleshooting/.

| Symptom | Likely cause | Page section |
|---|---|---|
| `too many open files` | The shell limit is too low | [Local development](https://myriarch.dev/docs/operations/troubleshooting/#local-development) |
| `address already in use` or "refusing to start dev mode" | Port 8080 or 54329 is taken, or the settings look like production | [Local development](https://myriarch.dev/docs/operations/troubleshooting/#local-development) |
| `/readyz` answers 503 | The database or the event bus is not ready | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| GitOps status `error`, or Git changes do not arrive | Validation error, or no sync trigger yet | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| A sync fails with a `reason` such as `auth_failed` or `unknown_ca` (Available from v0.4.0) | Token, access, outbound policy, CA or branch of the Git connection | [GitOps fetch errors](https://myriarch.dev/docs/operations/troubleshooting/#gitops-fetch-errors) |
| `x509: certificate signed by unknown authority` | The server does not know the CA of the target (`outbound.caFile`) | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| The installer ends with `ERROR [<code>]` | The code names the cause | [Installing a host](https://myriarch.dev/docs/operations/troubleshooting/#installing-a-host-from-the-server) |
| An agent does not appear, or the handshake answers 401 | Missing or wrong enrollment token | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| An agent is `unassigned` | No selector matches, or two fleets have the same priority | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| "the instance uid is bound to another credential" | A cloned machine, or a host with another token than at its first registration; an admin releases the binding with `POST /api/v1/agents/{id}/actions/reenroll` | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| A rollout waits in `waiting_approval`, is `paused` or `failed`, or its targets stay `pending` or in `waiting_window` | The decision table of [references/operate-rollouts.md](references/operate-rollouts.md) | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| OIDC sign-in fails | Issuer mismatch or no role matched | [Sign-in](https://myriarch.dev/docs/operations/troubleshooting/#sign-in) |

## Where to go next

- https://myriarch.dev/docs/getting-started/first-fleet-and-rollout/: write a fleet and roll out a change in waves.
- https://myriarch.dev/docs/tasks/manage-many-collectors/: the path from an empty repository to the first rollout.
- https://myriarch.dev/docs/tasks/connect-a-real-supervisor/: a real OpAMP Supervisor and collector on one machine.
- https://myriarch.dev/docs/operations/production-checklist/: the settings that matter outside a laptop.
- https://github.com/myriarch/myriarch/issues/new?template=installation-report.yml: report how an installation went.
- https://myriarch.dev/project/faq/ and https://myriarch.dev/project/what-is-myriarch/.
