<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/myriarch-horizontal-dark.svg">
    <img alt="myriarch" src="assets/brand/myriarch-horizontal.svg" width="360">
  </picture>
</p>

<p align="center"><strong>A GitOps-governed fleet manager for OpenTelemetry Collectors, built on OpAMP.</strong></p>

<p align="center">Website: <a href="https://myriarch.dev">myriarch.dev</a> (documentation and API reference). The documentation sources are in <a href="docs/">docs/</a>.</p>

<p align="center">
  <a href="https://github.com/myriarch/myriarch/actions/workflows/ci.yml?query=branch%3Amain"><img alt="CI" src="https://github.com/myriarch/myriarch/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/myriarch/myriarch/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/myriarch/myriarch?sort=semver"></a>
  <a href="LICENSE"><img alt="License: Apache-2.0" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/myriarch/myriarch"><img alt="OpenSSF Scorecard" src="https://api.scorecard.dev/projects/github.com/myriarch/myriarch/badge"></a>
  <a href="https://www.bestpractices.dev/projects/16568"><img alt="OpenSSF Best Practices" src="https://www.bestpractices.dev/projects/16568/badge"></a>
</p>

Myriarch is an open-source OpAMP server and fleet manager for OpenTelemetry Collectors. It manages fleets of OpenTelemetry
Collector Contrib instances over [OpAMP](https://github.com/open-telemetry/opamp-spec) and is designed for around 1,000
collectors, with headroom up to 5,000 (design targets, not measured limits), spread over edge sites, data centers, cloud and
Kubernetes. [What is Myriarch?](https://myriarch.dev/project/what-is-myriarch/) has the facts, and the
[comparison](https://myriarch.dev/project/comparison/) shows when it fits.

## The problem it solves

Collectors run under the upstream OpAMP Supervisor. The supervisor manages configuration, health and restarts, but it
cannot replace the collector binary (see [docs/design/upstream-notes.md](docs/design/upstream-notes.md)). Fleets
therefore end up with many versions and hand-made update procedures.

Myriarch closes that gap and keeps operators in control:

- **Git sets the frame, the UI operates within it.** Blueprints, fleets, rollout policies and the allowed collector
  versions live in a Git repository. The UI chooses within that frame (for example, a target version from the allowed
  range) and never edits the declared state.
- **Changes are audited.** Every state-changing action of operators and API clients is recorded in the audit log, and so are the creation, pause, rollback and end of every rollout.
- **Changes roll out in waves.** Canary groups, percentage steps, approvals, health gates, failure thresholds,
  pause, abort, rollback and maintenance windows in the local time zone of each site.

## Features

- **Overview:** every collector with version, health, effective configuration and components, live.
- **Version awareness:** new upstream releases are detected, breaking changes are extracted, outdated collectors are flagged.
- **Controlled updates:** configuration and version rollouts in waves, with approvals, health gates, pause and rollback.
- **Blueprints:** layered, parameterized configurations, rendered on the server into one configuration per collector.
- **Exchangeable executors:** the host agent `myriarch-updater`, a webhook, an AWX call or (experimental) a pull request in the deployment repository (`gitops-pr`) updates the collector.
- **GitOps:** `myrctl validate` and `myrctl render` check pull requests in CI.
- **Operations:** OIDC single sign-on, roles, API tokens, an audit log and several replicas on PostgreSQL.

## Status

Myriarch is **alpha**; the current release line is 0.3.x. Release candidates (`vX.Y.Z-rc.N`) are published as GitHub pre-releases; all releases are on the
[releases page](https://github.com/myriarch/myriarch/releases). Interfaces, configuration and the GitOps format
(`myriarch.dev/v1alpha1`) can still change. Every release, release candidates included, is signed keyless and carries build
provenance; [verify it](docs/security/verify-releases.md) before you run it.

The support level of each component (the server and the web UI are alpha; the server chart, Docker Compose (production), Linux hosts and the container mode are beta; Windows
hosts, the collector chart and the `gitops-pr` executor are experimental) and the tested platforms are in
[Support levels and tested platforms](docs/operations/tested-platforms.md).
Upgrades are described in [Upgrade myriarch](docs/operations/upgrade.md). Plans are in
[ROADMAP.md](ROADMAP.md).

## Quickstart

### Try it with Docker

You need only Docker. This starts the server, PostgreSQL and 200 simulated collectors from the release images:

```bash
TAG=$(basename "$(curl -fsSLo /dev/null -w '%{url_effective}' https://github.com/myriarch/myriarch/releases/latest)")
curl -fsSLO "https://raw.githubusercontent.com/myriarch/myriarch/${TAG}/deploy/compose/quickstart.yaml"
docker compose -f quickstart.yaml up -d
```

Open <http://localhost:8080> and sign in as `admin` / `admin`. After a few seconds the 200 simulated collectors appear in the
three example fleets `linux-hosts`, `windows-hosts` and `k8s-gateway`.

> **Development mode is not for production.** The logins and the enrollment token are well known and the server has no TLS.
> For a real installation read the [production checklist](docs/operations/production-checklist.md).

Stop with `docker compose -f quickstart.yaml down`. More: [Docker Compose](docs/getting-started/docker-compose.md).

### Your first host, for production

[First host in 15 minutes](docs/getting-started/first-host.md) starts the production Compose setup (TLS, secrets as files), puts the
GitOps template into your own repository and brings one Linux host into its fleet. CI runs its commands.

### With an AI coding agent

An agent skill leads you from a first trial to day-2 operations: production installs, GitOps, hosts, version updates, rollouts,
upgrades and backups. Install it with
`npx skills add myriarch/myriarch`, or in Claude Code with `/plugin marketplace add myriarch/myriarch` and
`/plugin install myriarch@myriarch`. See [Getting started](docs/getting-started/_index.md#with-an-ai-coding-agent).

### Kubernetes on your machine

[Kubernetes on kind](docs/getting-started/kubernetes-kind.md) installs the Helm charts of the server and the collector on a
local kind cluster (about ten minutes, needs Docker) and leads you through a first configuration and version rollout. For your
own cluster, see [Install with Helm](docs/operations/install-helm.md).

### From source

To build and run from a checkout (Go, Node.js, pnpm and `make`; `make dev` starts the server with an embedded PostgreSQL and
`make sim` connects 1,000 simulated collectors), follow [Local development](docs/getting-started/local-dev.md). To change the
code, read [CONTRIBUTING.md](CONTRIBUTING.md).

### Connect a real collector

Create an enrollment token in the UI. The dialog *Add host* renders the install command for Linux or Windows, which you copy
to the host. The step-by-step guide is [docs/tasks/connect-a-host.md](docs/tasks/connect-a-host.md).

## Architecture

```mermaid
flowchart LR
    subgraph fleet["Collector hosts"]
        direction TB
        edge["Edge sites<br/>Supervisor + collector<br/>+ myriarch-updater"]
        dc["Data centers<br/>Supervisor + collector<br/>+ myriarch-updater"]
        cloud["Cloud and Kubernetes<br/>Supervisor + collector"]
    end

    subgraph server["myriarchd (several replicas)"]
        direction TB
        opamp["OpAMP endpoint<br/>/v1/opamp (WebSocket)"]
        ui["Web UI and REST API<br/>SSO, roles, audit"]
        gitops["GitOps syncer<br/>render blueprints, assign fleets"]
        rollout["Rollout engine<br/>waves, approvals, health gates<br/>maintenance windows"]
        release["Release tracker"]
        artifact["Artifact cache<br/>SHA-256 and Sigstore"]
    end

    db[("PostgreSQL")]
    repo[("GitOps repository<br/>blueprints, fleets, policies")]
    upstream[("Release source<br/>or internal mirror")]
    ops["Operators<br/>(browser)"]
    ext["Webhook, AWX,<br/>Kubernetes pipeline"]
    chat["Chat and webhook<br/>notifications"]
    ci["CI with myrctl<br/>validate, render"]

    edge <-->|"status, health, config,<br/>remote config, package offers"| opamp
    dc <--> opamp
    cloud <--> opamp
    ops -->|"HTTPS"| ui
    repo -->|"Git"| gitops
    ci -.->|"checks pull requests and merge requests"| repo
    upstream --> release
    upstream --> artifact
    server --- db
    rollout -->|"version update (executor)"| ext
    release -->|"new version"| chat
```

Every collector runs under the OpAMP Supervisor and keeps a WebSocket connection to `myriarchd`. The server renders the
blueprints of the GitOps repository per fleet, distributes configurations and versions through the rollout engine in
waves, and reports new upstream releases. State lives in PostgreSQL, so several `myriarchd` replicas can run in
parallel. Details: [docs/architecture.md](docs/architecture.md).

## Components

| Component | Purpose |
|---|---|
| `myriarchd` | The server: OpAMP endpoint, REST API, web UI, GitOps syncer, rollout engine, release tracker and artifact cache. |
| `myrctl` | The CLI that validates and renders a GitOps repository in CI ([reference](docs/reference/cli/myrctl.md)). |
| `myriarch-updater` | The host agent that updates collector binaries (systemd, Windows service, container mode). |
| `myriarch-sim` | The load simulator for thousands of simulated collectors. |
| Helm charts | [`deploy/helm/myriarch`](deploy/helm/myriarch/README.md) installs the server and [`deploy/helm/myriarch-collector`](deploy/helm/myriarch-collector/README.md) the collectors on Kubernetes. |
| Container images | `ghcr.io/myriarch/myriarch` and `ghcr.io/myriarch/myriarch-updater` for `linux/amd64` and `linux/arm64`, with a tag per release and no `latest`. |

## Documentation

The documentation is published at <https://myriarch.dev/docs/>; the sources are in [docs/](docs/_index.md).

- [Getting started](docs/getting-started/_index.md): Docker Compose, kind or source to a running system
- [Concepts](docs/concepts/_index.md), [Tasks](docs/tasks/_index.md) and [Operations](docs/operations/_index.md)
- [Reference](docs/reference/_index.md): GitOps schema, command line, [REST API](api/openapi.yaml)
- [Security model](docs/security/_index.md), [architecture](docs/architecture.md) and [decision records](docs/adr/README.md)

## Community and contributing

Contributions are welcome: bug reports, documentation, tests and code. Start with [CONTRIBUTING.md](CONTRIBUTING.md). See also
[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md), [SECURITY.md](SECURITY.md) (report vulnerabilities privately),
[GOVERNANCE.md](GOVERNANCE.md), [ROADMAP.md](ROADMAP.md), [CHANGELOG.md](CHANGELOG.md) and [ADOPTERS.md](ADOPTERS.md).

## License

The source code is licensed under the Apache License 2.0 ([LICENSE](LICENSE)). The Markdown documentation and the brand artwork
are licensed under CC-BY-4.0. GOVERNANCE.md and CONTRIBUTOR_LADDER.md (adapted from an Apache-2.0 template), the GitOps
template in `gitops-template/`, the agent skill in `plugins/` and code snippets inside the documentation are Apache-2.0;
third-party test fixtures keep their upstream license (see [REUSE.toml](REUSE.toml)). The repository follows the [REUSE specification](https://reuse.software/spec-3.3/), and the notices of the third-party software in the binaries are in
[THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).

## Trademarks

OpenTelemetry, Kubernetes and CNCF are trademarks of The Linux Foundation. Myriarch is an independent project; it is not
affiliated with or endorsed by The Linux Foundation or the OpenTelemetry project. Third-party names are used only to
describe compatibility ([ADR-0016](docs/adr/0016-trademark-usage-and-name-protection.md)).
