<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/myriarch-horizontal-dark.svg">
    <img alt="myriarch" src="assets/brand/myriarch-horizontal.svg" width="360">
  </picture>
</p>

<p align="center"><strong>A GitOps-governed fleet manager for OpenTelemetry Collectors, built on OpAMP.</strong></p>

<p align="center">Website: <a href="https://myriarch.dev">myriarch.dev</a> (documentation and API reference). <a href="CODE_SIGNING_POLICY.md">Code signing policy</a>. The documentation sources are in <a href="docs/">docs/</a>.</p>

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

Myriarch is **alpha**; the current release line is 0.4.x. Interfaces, configuration and the GitOps format can still change.
The support level of every component and the tested platforms are in
[Support levels and tested platforms](docs/operations/tested-platforms.md).

## The problem it solves

Collectors run under the upstream OpAMP Supervisor. The supervisor manages configuration, health and restarts, but it
cannot replace the collector binary (see [docs/design/upstream-notes.md](docs/design/upstream-notes.md)). Fleets
therefore end up with many versions and hand-made update procedures. Myriarch closes that gap and keeps operators in control:

- **Git sets the frame, the UI operates within it.** Blueprints, fleets, rollout policies and the allowed collector
  versions live in a Git repository. The UI chooses within that frame (for example, a target version from the allowed
  range) and never edits the declared state.
- **Changes roll out in waves.** Canary groups, percentage steps, approvals, health gates, failure thresholds,
  pause, abort, rollback and maintenance windows in the local time zone of each site.
- **Every state-changing action is audited.** The audit log records the actions of operators and API clients, and the
  creation, pause, rollback and end of every rollout.
- **Exchangeable executors update the collector binary:** the host agent `myriarch-updater`, a webhook, an AWX call or
  (experimental) a pull request in the deployment repository (`gitops-pr`).
- **Everything in one place:** every collector with version, health and effective configuration, new upstream releases with
  their breaking changes, OIDC single sign-on, roles, API tokens and several replicas on PostgreSQL. `myrctl validate` and
  `myrctl render` check pull requests of the GitOps repository in CI.

Details: [docs/architecture.md](docs/architecture.md).

## Quickstart

### Try it with Docker

You need Docker, `curl` and a POSIX shell (on Windows, WSL or Git Bash). This starts the server, PostgreSQL and 200 simulated
collectors from the release images:

```bash
TAG=$(basename "$(curl -fsSLo /dev/null -w '%{url_effective}' https://github.com/myriarch/myriarch/releases/latest)")
curl -fsSLO "https://raw.githubusercontent.com/myriarch/myriarch/${TAG}/deploy/compose/quickstart.yaml"
docker compose -f quickstart.yaml up -d
```

Open <http://localhost:8080> and sign in as `admin` / `admin`. After a few seconds the 200 simulated collectors appear in the
three example fleets `linux-hosts`, `windows-hosts` and `k8s-gateway`.

> **Development mode is not for production.** The logins and the enrollment token are well known and the server has no TLS.
> The quickstart publishes its port on loopback only (127.0.0.1); never expose it. For a real installation start with
> [First host in 15 minutes](docs/getting-started/first-host.md) and read the
> [production checklist](docs/operations/production-checklist.md).

Stop with `docker compose -f quickstart.yaml down`. More: [Docker Compose](docs/getting-started/docker-compose.md).

### Your first host, for production

[First host in 15 minutes](docs/getting-started/first-host.md) starts the production Compose setup (TLS, secrets as files), puts the
GitOps template into your own repository and brings one Linux host into its fleet. CI runs its commands. To enroll more hosts,
create an enrollment token in the UI and use the dialog *Add host*
([Connect a host](docs/tasks/connect-a-host.md)).

### Other ways in

- **Kubernetes on your machine:** [Kubernetes on kind](docs/getting-started/kubernetes-kind.md) installs both Helm charts on a
  local kind cluster in about ten minutes. For your own cluster, see [Install with Helm](docs/operations/install-helm.md).
- **From source:** [Local development](docs/getting-started/local-dev.md) builds and runs a checkout (Go, Node.js, pnpm and
  `make`). To change the code, read [CONTRIBUTING.md](CONTRIBUTING.md).
- **With an AI coding agent:** the agent skill leads you from a first trial to day-2 operations. Install it with
  `npx skills add myriarch/myriarch`, or in Claude Code with `/plugin marketplace add myriarch/myriarch` and
  `/plugin install myriarch@myriarch` ([details](docs/getting-started/_index.md#with-an-ai-coding-agent)).

## Documentation

The documentation is published at <https://myriarch.dev/docs/>; the sources are in [docs/](docs/_index.md). It has two manuals:

- [User manual](docs/tasks/_index.md): hosts, the Git repository, rollouts, versions and releases.
- [Administrator manual](docs/operations/_index.md): install, authentication, hardening, upgrade, backup, monitoring and
  troubleshooting.
- [Concepts](docs/concepts/_index.md), [Reference](docs/reference/_index.md) (GitOps schema, command line,
  [REST API](api/openapi.yaml)), the [security model](docs/security/_index.md), [how to verify a release](docs/security/verify-releases.md)
  and the [decision records](docs/adr/README.md).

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
