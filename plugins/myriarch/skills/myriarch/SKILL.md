---
name: myriarch
description: Guides users of Myriarch, the open-source OpAMP server and GitOps fleet manager for OpenTelemetry Collectors, from a first local trial to a managed fleet. Use when the user mentions myriarch, myriarchd, myrctl, myriarch-updater or myriarch-sim, or wants to try an OpAMP server locally (Docker Compose, kind or from source), manage OpenTelemetry Collector fleets from Git, write or validate fleets, blueprints and rollout policies, connect Linux or Windows hosts, roll out a collector configuration or version in waves, or troubleshoot an installation. Not for changing the Myriarch source code; contributors follow AGENTS.md in the repository.
license: Apache-2.0
---

# Myriarch

## What Myriarch is

Myriarch manages fleets of OpenTelemetry Collectors over OpAMP. It ships four binaries: `myriarchd` (server with OpAMP
endpoint, REST API, web UI, GitOps syncer and rollout engine), `myrctl` (validates and renders GitOps repositories),
`myriarch-updater` (host agent for collector binary updates) and `myriarch-sim` (load simulator). Git sets the frame
(blueprints, fleets, rollout policies, allowed collector versions); the web UI and the API choose within it, and every
operator action is audited. The upstream OpAMP Supervisor cannot replace the collector binary, so version updates go
through executors (the updater, a webhook, AWX, `gitops-pr` or `manual`; see https://myriarch.dev/docs/concepts/executors/).
The status is alpha. https://myriarch.dev/llms.txt is the index of the main pages and https://myriarch.dev/sitemap.xml
lists every page: fetch them before you guess a URL.

## Rules for the agent

- Ask before you start or delete containers, clusters, services, installers or data.
- Never act on a production server or real hosts without explicit confirmation. Never push to a Git server without asking.
- Development mode and its well-known logins are only for a local trial on loopback: never add `--allow-nonlocal` yourself, and never publish a
  port beyond 127.0.0.1. The Compose quickstart sets the flag inside the container and publishes its port on 127.0.0.1 only.
- Never ask for a secret in chat. Give the user a command that reads it without echo into a file with mode 0600 or into a
  Kubernetes Secret, and use `*File` settings, `${env:NAME}` or `${file:...}`. If a secret is pasted anyway, use it only for
  that step and recommend rotating it.
- No secrets in Git, command-line arguments, URLs or logs (`MYRIARCH_ENROLLMENT_TOKEN` rather than `--token`).
- Verify release files with cosign before you run them, and pin images by digest.
- Never weaken a control to get past an error: no `--insecure`, no skipped verification, no `artifacts.allowUnverified`, no
  `opamp.requireEnrollmentToken: false` without mTLS.
- Use neutral example values: `example.com` and `.test` hosts, the fleets `linux-hosts`, `windows-hosts` and `k8s-gateway`.
- Check the server version first (`myriarchd version`, or `GET /api/v1/system/info`) and respect the notes "Available from
  vX.Y.Z" in the documentation.
- Report security problems only through the private reporting that
  https://github.com/myriarch/myriarch/blob/main/SECURITY.md describes, never in a public issue.

## Choose a starting path

| Path | Choose it when | Details |
|---|---|---|
| Docker Compose (first and recommended) | Only Docker is available | https://myriarch.dev/docs/getting-started/docker-compose/ |
| kind quickstart | Docker with at least 6 GiB of memory and 4 CPUs for its VM, and Go | https://myriarch.dev/docs/getting-started/kubernetes-kind/ |
| From source | Go, Node.js and pnpm are available, or the user writes fleets | https://myriarch.dev/docs/getting-started/local-dev/ |
| A real installation | Production | https://myriarch.dev/docs/operations/install-helm/ and https://myriarch.dev/docs/operations/production-checklist/ |

For a real installation, only point to these two pages and follow them with the user. Read the newest release that is not a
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
5. Connect the server. Set `gitops.repoUrl`, `gitops.branch` (default `main`) and `gitops.path` (`config`), and give it a
   read-only token: `gitops.auth.username` with `gitops.auth.tokenFile`. In the Helm chart the token is the key `git-token`
   of the Secret `myriarch-secrets`, and the settings are under `config.gitops`, with `config.gitops.enabled: true`
   (https://myriarch.dev/docs/operations/install-helm/#connect-the-gitops-repository). Settings:
   https://myriarch.dev/docs/reference/configuration/.
6. Sync by webhook (`POST /api/v1/gitops/webhook`, secret from `gitops.webhookSecretFile`) or by polling
   (`gitops.pollInterval`, 60 seconds by default). `POST /api/v1/gitops/actions/sync` syncs at once.
   `GET /api/v1/gitops/status` shows `state: ok` when the state is applied; an invalid state is never applied and its
   issues are listed with file and line.

## Write fleets, blueprints and rollout policies

Load [references/gitops-files.md](references/gitops-files.md) first. Then:

1. Start from the closest file in `gitops-template/config` (or `examples/quickstart` for the demo setup).
2. Add one sample agent in `samples/agents/` for every kind of host, so that every fleet is rendered.
3. From the root of the repository, run `myrctl validate --strict --components ci/<component list>.json config` and
   `myrctl render --dir config --sample <name>` for each fleet. For a copy of `examples/quickstart` (objects in its root,
   no `ci/`), run them from the myriarch checkout with `--components examples/sim/components-otelcol-contrib-<version>.json`
   and the copy as directory. Show the user the rendered difference: render each fleet before and after the change and compare the two
   outputs (`git diff` shows only the source change).
4. Open a merge request. Reference: https://myriarch.dev/docs/reference/gitops-schema/ and
   https://myriarch.dev/docs/concepts/gitops/.

## Connect hosts or simulate a fleet

- **Linux and Windows hosts.** In the web UI open Agents, then Add host (the server release must have the dialog; see the page). The dialog renders one command per
  platform. On a host that records its input (shell history, PowerShell transcription), choose "Token from a file" so that
  the token never appears in the command. The server needs an https `server.publicUrl` for this. The manual, verified path
  is on the same page: https://myriarch.dev/docs/tasks/connect-a-host/.
- **Kubernetes.** The Helm chart `myriarch-collector` runs a gateway or a node agent:
  https://myriarch.dev/docs/operations/install-collector-helm/.
- **Support levels.** Check https://myriarch.dev/docs/operations/tested-platforms/ for the release in use: at the time of
  writing Linux with systemd is beta and Windows is experimental.
- **Check.** The host appears under Agents in the expected fleet, online, with the configuration `in_sync`.
- **Errors.** The installer ends with `ERROR [<code>] <message>`; the codes are on
  https://myriarch.dev/docs/operations/troubleshooting/#installing-a-host-from-the-server.
- **Simulation.** `make sim` (from source) or `myriarch-sim run --profile examples/sim/mixed-fleet.yaml --server ws://localhost:8080/v1/opamp --agents 50`. A server
  that requires enrollment tokens needs the token in the environment variable `MYRIARCH_ENROLLMENT_TOKEN`, never in
  `--token`. Details: https://myriarch.dev/docs/tasks/simulate-a-fleet/.

## Roll out a change

- A **configuration change** is a commit (merge request) that changes a blueprint, a fleet or the inventory. The server
  creates one rollout per affected fleet and runs it in the waves of the rollout policy.
- A **version change** is `spec.collector.version` in Git, or a choice in the UI within the allowed selection: the fleet
  page, section "Target version", button "Update version" (the fleet needs `spec.update.selection.enabled`, a `versionRange` or a `versions` list, and an update executor other than
  `none`). Switch the component list first. Never change configuration and version in one merge request.
- **Approve** a wave with the button on the rollout page, or with
  `POST /api/v1/rollouts/{id}/actions/approve` and the body `{"wave": 1, "reason": "canary hosts are healthy"}`. Waves count
  from 0, and `reason` is optional.
- **Failures.** The policy's `onFailure` is `rollback` or `pause`. The actions `pause`, `resume`, `abort`, `rollback` and
  `retry-failed` live under `/api/v1/rollouts/{id}/actions/`; they take an optional `reason`. `git revert` is the normal way
  back. A rollback contradicts Git, so the agents show `drift` until Git is corrected.
- **API access.** In development mode, sign in with `POST /api/v1/auth/dev-login` and send the CSRF header on changes
  (https://myriarch.dev/docs/getting-started/local-dev/#call-the-rest-api). Elsewhere use an API token (prefix `myra_`,
  created under Settings, tab Tokens, sub-tab API tokens) that the user keeps in an environment variable and sends as
  `Authorization: Bearer`; it needs no CSRF header.

Details: https://myriarch.dev/docs/tasks/roll-out-a-config-change/ and
https://myriarch.dev/docs/tasks/roll-out-a-collector-version/.

## Verify releases

Verify `checksums.txt` with cosign and its Sigstore bundle, check every file against it, and pin container images by
digest. The commands and the signing identity are on https://myriarch.dev/docs/security/verify-releases/.

## Troubleshoot

First steps, in this order:

1. Read the log of `myriarchd` and `myriarchd version`.
2. `curl localhost:8080/readyz` (adjust the address): `ready`, or 503 `not ready` (the cause is in the log).
3. `GET /api/v1/gitops/status`, and `myrctl validate --strict` on the repository.
4. The page of the agent or rollout in the UI.
5. The table below, then https://myriarch.dev/docs/operations/troubleshooting/.

| Symptom | Likely cause | Page section |
|---|---|---|
| `too many open files` | The shell limit is too low | [Local development](https://myriarch.dev/docs/operations/troubleshooting/#local-development) |
| `address already in use` or "refusing to start dev mode" | Port 8080 or 54329 is taken, or the settings look like production | [Local development](https://myriarch.dev/docs/operations/troubleshooting/#local-development) |
| `/readyz` answers 503 | The database or the event bus is not ready | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| GitOps status `error`, or Git changes do not arrive | Validation error, or no sync trigger yet | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| `x509: certificate signed by unknown authority` | The server does not know the CA of the target (`outbound.caFile`) | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| The installer ends with `ERROR [<code>]` | The code names the cause | [Installing a host](https://myriarch.dev/docs/operations/troubleshooting/#installing-a-host-from-the-server) |
| An agent does not appear, or the handshake answers 401 | Missing or wrong enrollment token | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| An agent is `unassigned` | No selector matches, or two fleets have the same priority | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| "the instance uid is bound to another credential" | A cloned machine or a re-enrolled host | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| A rollout waits in `waiting_approval` or is `paused` | A wave needs approval, or the failure threshold was reached | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| A version rollout stays `pending` | The artifact is still downloading or failed verification | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| OIDC sign-in fails | Issuer mismatch or no role matched | [Sign-in](https://myriarch.dev/docs/operations/troubleshooting/#sign-in) |

## Where to go next

- https://myriarch.dev/docs/getting-started/first-fleet-and-rollout/: write a fleet and roll out a change in waves.
- https://myriarch.dev/docs/tasks/manage-many-collectors/: the path from an empty repository to the first rollout.
- https://myriarch.dev/docs/tasks/connect-a-real-supervisor/: a real OpAMP Supervisor and collector on one machine.
- https://myriarch.dev/docs/operations/production-checklist/: the settings that matter outside a laptop.
- https://myriarch.dev/project/faq/ and https://myriarch.dev/project/what-is-myriarch/.
