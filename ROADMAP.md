# Roadmap

This roadmap lists what the released versions of myriarch contain, what comes next, what is intended for later and what is deliberately not planned. It describes direction, not commitments: items move when contributors, users and upstream projects move. Decisions that shape the roadmap are recorded in the [decision records](docs/adr/README.md), and the current design is in [docs/architecture.md](docs/architecture.md).

Support levels apply to every item. In v0.1.0, container mode and Linux hosts are **beta**, Windows hosts are **experimental**, and the Helm chart is **experimental** ([ADR-0021](docs/adr/0021-publication-gates-and-v0-1-0-scope.md)). In v0.2.0, the server chart is **beta**, the collector chart is **experimental**, and the levels of hosts and container mode stay as they are. In v0.3.0, the `gitops-pr` executor is **experimental**. In v0.4.0, the production setup with Docker Compose is **beta** and all other levels stay as they are; the table is in [Support levels and tested platforms](docs/operations/tested-platforms.md).

## Released: v0.1.0 (alpha)

The scope of the first release is fixed by [ADR-0021](docs/adr/0021-publication-gates-and-v0-1-0-scope.md).

### Server (`myriarchd`)

- OpAMP server, agent inventory, live web UI.
- Assignment of agents to fleets, server-side rendering of blueprints, config rollouts and version rollouts with waves, approvals, maintenance windows, and pause, abort and rollback.
- Release tracking with breaking changes from the upstream changelogs, and notifications to Microsoft Teams, Slack and generic webhooks.
- The target version of a fleet can be chosen in the UI within a frame that Git declares, with live progress per target ([ADR-0013](docs/adr/0013-target-version-from-the-ui-within-the-git-frame.md)).
- Audit log, sign-in with OIDC or the bootstrap admin ([ADR-0025](docs/adr/0025-login-without-enterprise-idp.md)), roles and API tokens.
- High availability with several replicas on one PostgreSQL database.

### Agents and tools

- `myriarch-updater` for Linux hosts (systemd), Windows hosts (service) and container mode in a pod. Container mode is beta (see [container mode](docs/design/container-mode.md)).
- Executors `updater`, `webhook`, `awx` and `manual`.
- `myrctl validate` and `myrctl render` for CI of the GitOps repository, and `myriarch-sim` as a load simulator.

### Delivery and project

- A Helm chart that installs with default values, Docker Compose files, installation scripts for Linux and Windows hosts.
- CI and signed multi-architecture images (`linux/amd64` and `linux/arm64`) of the server and the updater, built from the release binaries and running as user 65532 ([ADR-0023](docs/adr/0023-keyless-release-signing.md), [ADR-0024](docs/adr/0024-container-registry-and-image-set.md)).
- English README and quickstart, the community files, and the English core documentation, including tutorials for a first fleet and rollout and for Docker Compose, a guide for the installation with Helm, and generated references for the command line, the REST API, the server configuration, the environment variables and the metrics.

**Not in v0.1.0:** the signed OCI chart, the kind quickstart and the collector chart (see v0.2.0), a published collector image, a separate image of `myrctl` (the binary is in the release archives and in the server image), the `gitops-pr` executor (see v0.3.0), and the MCP server.

## Released: v0.2.0, "Kubernetes-ready"

[ADR-0021](docs/adr/0021-publication-gates-and-v0-1-0-scope.md) names the scope. The upgrade from v0.1.0 is in the [upgrade notes](docs/operations/upgrade-to-v0-2-0.md).

- Hosts with one command: the server renders the installation command for Linux and Windows hosts, and the installers check the host first.
- Publication of the server chart as a signed OCI artifact.
- A chart for the collector, which runs the unchanged upstream images, signed as well.
- A quickstart on kind, tested on two Kubernetes versions.
- Protection of OpAMP Bridge agents and a compare-and-set for fleet assignments.
- A bounded failover of the leader after a hard failure (`ha.leaderSessionTimeout`).

**v0.2.1** is a patch release: Go 1.27.4 for GO-2026-6859 and links in the packaged chart READMEs that resolve on Artifact Hub. It needs no migration, adds no setting and keeps the support levels of v0.2.0; the upgrade notes are in the [changelog](CHANGELOG.md).

## Released: v0.3.0, "Operations and updates on Kubernetes"

The scope is recorded in [ADR-0048](docs/adr/0048-release-scope-of-v0-3-0-to-v0-6-0.md); the upgrade notes are in the [changelog](CHANGELOG.md) and in [Upgrade myriarch](docs/operations/upgrade.md).

- **A tested upgrade path.** The upgrade from the previous minor version is tested automatically, on kind and on a Linux host. Windows is not part of it.
- **The operations manual:** upgrades, backup and restore, monitoring, air-gapped installation and an artifact mirror. High availability is documented since v0.2.0.
- **Version updates on Kubernetes** ([ADR-0026](docs/adr/0026-collector-version-updates-on-kubernetes.md)). The experimental `gitops-pr` executor: an update opens a pull or merge request in the deployment repository that bumps the collector image. Completion is still decided by the version the agent reports. Container mode stays an explicit opt-in for air-gapped and edge clusters.
- The Windows files of v0.3.0 ship without an Authenticode signature, under a reviewed exception for this tag ([ADR-0034](docs/adr/0034-authenticode-signing-of-windows-release-artifacts.md), [ADR-0048](docs/adr/0048-release-scope-of-v0-3-0-to-v0-6-0.md)); see Authenticode signing under "Later".

## Released: v0.4.0, "Easy to start"

The scope is recorded in [ADR-0048](docs/adr/0048-release-scope-of-v0-3-0-to-v0-6-0.md); the upgrade notes are in the [changelog](CHANGELOG.md) and in [Upgrade myriarch](docs/operations/upgrade.md).

- **First-time setup in the web UI:** a Get started card, the dialog **Connect repository**, which writes the Helm values, the `myriarchd.yaml` block and the token command in the browser without seeing a token, a fleet check and a CA file in the Add host dialog, and next steps on empty pages and first-run errors.
- **Installation for production:** Docker Compose on one host with TLS, PostgreSQL and a Git source over HTTPS (beta), and the production profile of the Helm chart, both installed in CI; the hardening guide; and the start page [First host in 15 minutes](docs/getting-started/first-host.md), whose commands run in CI.
- **The documentation split** into a user manual and an administrator manual, with a page on network flows and firewall rules.
- The Windows files of v0.4.0 ship without an Authenticode signature, under a reviewed exception for this tag ([ADR-0034](docs/adr/0034-authenticode-signing-of-windows-release-artifacts.md)); see Authenticode signing under "Later".

**v0.4.1** is a patch release: the Linux installer works on hosts that mount `/tmp` with `noexec`, the Windows updater retries when another process holds the new collector binary, the database, connection and resource notes of the Helm guide and the chart are corrected, an `/opt/myriarch` that other accounts can change is refused, and the optional GitHub token of the release tracker is documented. It needs no migration, adds no setting and keeps the support levels of v0.4.0; the upgrade notes are in the [changelog](CHANGELOG.md). Its Windows files ship without an Authenticode signature, under a reviewed exception for this tag ([ADR-0034](docs/adr/0034-authenticode-signing-of-windows-release-artifacts.md)).

## Next

The order of the next two versions is recorded in [ADR-0048](docs/adr/0048-release-scope-of-v0-3-0-to-v0-6-0.md) and [ADR-0057](docs/adr/0057-runtime-branding-after-beta.md), which moves runtime branding out of v0.6.0. It names no dates: what is not finished when a version is cut moves to the next one.

### v0.5.0, "Run it in your organization"

- **Roles for fleet operators and auditors.**
- **Denied requests in the audit log**, audit filters and an export of audit data to a SIEM.
- **Compatibility and deprecation rules** on the support page (what alpha, beta and 1.x promise for the REST API, the configuration, the server chart values and the GitOps format), the changelog sections Deprecated and Removed, and a **security overview**.
- **Collector 0.166.0** as the tested and default version.
- **Version updates that survive** a cold server replica and short outages.
- **More kinds of hosts:** hosts that already run a supervisor and a collector, hosts behind proxies and with private CAs, and hardened RHEL-family hosts.
- **Kubernetes:** the production guide and the defaults of the chart.
- **The release tracker and the install plan**, and the rollout runbook.

### v0.6.0, "Preparing beta"

- **The GitOps format `myriarch.dev/v1beta1`** with a documented migration from `v1alpha1`.
- **The legacy collector files**, deprecated since v0.2.0, are removed.
- **An "Enterprise readiness" page** and a check of the conditions in "From alpha to beta".

MCP access, stage 1 follows v0.6.0 (see "Later"). The change to beta is not promised by this order: the conditions below stay as they are, and two of them, real hosts and feedback from users, depend on no version.

## From alpha to beta

Myriarch as a whole stays **alpha** until all of the following hold. The change to beta is recorded in a decision record that replaces the support levels of [ADR-0021](docs/adr/0021-publication-gates-and-v0-1-0-scope.md), and the README, the security policy and the release notes change with it. The support level of a single component, such as Linux hosts or container mode today, can change earlier.

- **Stable interfaces.** The GitOps format moves to `myriarch.dev/v1beta1` with a documented migration from `v1alpha1`. The REST API and the configuration keys of `myriarchd` change incompatibly only in a minor version, never in a patch release, and the changelog says how to migrate.
- **A tested upgrade path.** The upgrade from the previous minor version (Helm chart, database migrations, `myriarch-updater`) is documented and tested automatically.
- **Operations guides.** Upgrades, backup and restore, high availability and monitoring are documented.
- **Real hosts.** `myriarch-updater` and the installers pass the protocol in [Real hosts](docs/operations/tested-platforms.md#real-hosts) on real Linux hosts: machines or long-lived virtual machines outside CI that were not created for the run, with the vendor's default security settings, and every run includes a reboot. The condition holds when the beta candidate passed the protocol on two distributions, one of them from the RHEL family with its default SELinux mode (enforcing). Windows hosts stay experimental until their files are signed; a run on a real Windows machine is recorded on the support page but is not a condition.
- **Feedback from users.** At least three installations outside the maintainers have reported in a public channel (the issue form "Installation report", an issue or a discussion), one of them has run for 30 days including a version rollout, and no report of data loss is open.

The change to beta comes with the first minor version for which all five conditions hold; the earliest is v0.6.0.

## From beta to stable (1.0)

Within 1.x, an upgrade needs no change to the GitOps repository, the server configuration, the values of the server chart, API clients, scripts that call the command line, or dashboards; the web UI, log texts, the database schema and experimental components are outside this promise. 1.0 needs the GitOps format `myriarch.dev/v1`, at least two maintainers, a review of the security model by someone outside the maintainers, and organizations outside the maintainers that run Myriarch in production and have upgraded it in place. 1.0 has no date: until these hold, releases stay 0.x.

## Later

- **Runtime branding** ([ADR-0022](docs/adr/0022-white-label-and-neutral-examples.md)): product name, logo, favicon, primary color and an environment banner set through configuration, served by the server itself without loosening the content security policy. The feature gets its own control audit. It moved here from v0.6.0 ([ADR-0057](docs/adr/0057-runtime-branding-after-beta.md)).
- **MCP access, stage 1, after v0.6.0** ([ADR-0027](docs/adr/0027-mcp-principles.md)). A separate binary `myriarch-mcp` over stdio, read-only, authenticated with a personal API token that has a dedicated `mcp` purpose and acting strictly as the token owner. A design record with the tool catalog comes with the implementation.
- **Authenticode signing of the Windows release files** ([ADR-0034](docs/adr/0034-authenticode-signing-of-windows-release-artifacts.md)). Until then they carry the Sigstore signature of the release only.
- **Pull and merge requests from the UI for other changes**, for example raising a fleet's Git target version (GitLab and GitHub APIs), beyond the Kubernetes image update.
- **MCP, later stage:** an embedded `/mcp` endpoint with OAuth 2.1 and no token passthrough, and write tools after channel-independent controls exist: four-eyes approval for risky operations across UI, API, CLI and MCP, a distinct audit channel attribute, rate limits, a dry-run mode and a control audit. Wave approvals are never possible through MCP.
- **Supervisor binary updates** through `myriarch-updater` (package name `opampsupervisor`), and a supervisor-native executor once the upstream supervisor supports packages ([opentelemetry-collector-contrib #47272](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/47272)).
- **OpenTelemetry Operator integration** with the OpAMP Bridge as an agent type "cluster", and image rollouts through `spec.image`. Until then, agents identified as Bridge-managed receive no remote configuration unless explicitly opted in ([ADR-0026](docs/adr/0026-collector-version-updates-on-kubernetes.md)).
- **Compatibility check before sending a configuration:** mark an agent `Incompatible` when the components a configuration needs are missing.
- **Caches or relays near edge sites** to reduce download traffic for large fleets.
- **Own telemetry of the collectors** through the connection settings offer (`own_*`).
- **Notifications:** localized messages, more channels (for example e-mail and an incident-management service), and an event for many agents going offline at once (`agents.offline_bulk`).
- **Multi-tenancy** with namespaces.
- **Foundation path:** an application to the CNCF Sandbox once its criteria are met, among them several maintainers from different organizations and public adopters ([ADR-0028](docs/adr/0028-relationship-to-opentelemetry-and-foundation-path.md)).

## Not planned

- A Terraform provider.
- A project-owned collector distribution, or a proprietary in-process client that replaces the OpAMP Supervisor. The project builds on the upstream supervisor and the upstream collector.
- Updating the supervisor and `myriarch-updater` themselves in containers over OpAMP. Their image tag stays authoritative; the collector binary in the pod is updated by the updater in container mode ([ADR-0014](docs/adr/0014-binary-updates-in-the-pod-via-container-mode.md)).
- Sign-in with SAML, LDAP or a forward-auth proxy. Myriarch signs users in with OpenID Connect, and an OIDC broker connects such directories; the [authentication page](docs/operations/authentication.md#5-provider-recipes) has recipes, for example Dex with its LDAP connector.
- Editing declarative objects directly in the UI. They stay in Git ([ADR-0003](docs/adr/0003-gitops-as-source-of-truth.md)).
