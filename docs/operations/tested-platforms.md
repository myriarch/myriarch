---
title: "Support levels and tested platforms"
weight: 27
description: "Support levels, the rules for compatibility and deprecation, and the platforms of the automated tests: hosts, Docker Compose on one host and kind."
---

This page says what the project supports in v0.4.1 and on which platforms its automated tests run. A platform that is not
listed may work; the project has not tested it.

## Support levels

Myriarch as a whole is **alpha**. The level of a single component can be higher.

| Component | Level |
|---|---|
| `myriarchd` and the web UI | Alpha |
| Server Helm chart `deploy/helm/myriarch` | Beta |
| Docker Compose (production), `deploy/compose/production` | Beta |
| Collector Helm chart `deploy/helm/myriarch-collector` | Experimental |
| Linux hosts (systemd) | Beta |
| Windows hosts | Experimental |
| Container mode of `myriarch-updater` (Kubernetes pods) | Beta |
| Executor `gitops-pr` | Experimental |

- **Alpha:** works end to end, but interfaces, configuration and behavior can change without notice.
- **Beta:** covered by automated tests and the end-to-end and cluster probe runs; breaking changes are announced in the
  [changelog](../../CHANGELOG.md).
- **Experimental:** limited testing; it can change incompatibly or be removed.

The levels of v0.1.0 were: container mode and Linux hosts beta, Windows hosts and the Helm chart experimental
([ADR-0021](../adr/0021-publication-gates-and-v0-1-0-scope.md)). v0.2.0 raises the server chart to beta, and v0.3.0 adds the `gitops-pr` executor as experimental, and v0.4.0 adds Docker Compose (production) as beta.

## Compatibility and deprecation

These rules say what a release may change. They are normative ([ADR-0056](../adr/0056-compatibility-and-deprecation-rules.md)).
"Now" is the 0.x line. "From beta" starts when the project as a whole is beta (the conditions are in the
[roadmap](../../ROADMAP.md#from-alpha-to-beta)), and "From 1.0" restates the promise of the roadmap
([From beta to stable](../../ROADMAP.md#from-beta-to-stable-10)). The rules promise nothing beyond this table.

| Rule or interface | Now (0.x) | From beta | From 1.0 |
|---|---|---|---|
| Patch release | Never incompatible, except for a security fix that its notes name. | Same. | Same. |
| Minor release | May break an interface. Every break is in the "Upgrade notes" of the [changelog](../../CHANGELOG.md). | Breaks only with "Upgrade notes", and a removal or a rename was announced under "Deprecated" one minor release ahead. | Within 1.x an upgrade needs no change to the GitOps repository, the server configuration, the values of the server chart, API clients, scripts that call the command line, or dashboards. |
| GitOps `apiVersion` | A new version overlaps with the old one: the old one stays accepted for at least two minor releases. | Same. | Same. |
| New check of the GitOps format or of the chart | A warning for one minor release, then an error. A check that protects a security control can fail at once; the "Upgrade notes" name it. | A warning for one minor release, then an error, with an entry under "Deprecated". | Same. |
| REST API | Clients ignore fields that they do not know; new fields can appear in any release. A removal or a rename is in the "Upgrade notes". | Same, and a removal or a rename is announced under "Deprecated" one minor release ahead. | Same; no incompatible change within 1.x. |
| Settings, command-line flags and chart values | A removal or a rename is in the "Upgrade notes". A renamed setting keeps its old name as an alias for one minor release. | Same, and the removal of the alias is announced under "Deprecated". | Same; no incompatible change within 1.x. |
| Upgrade path | From the previous minor release, the server first. | Same. | Same. |
| Server and updater | Server N supports the updaters N and N-1 (see below). | Same. | Same. |

- **Deprecated and Removed.** The changelog lists an announcement under "Deprecated" and the removal under "Removed" (the order of
  the sections is in [Releasing](../releasing.md#release-a-candidate)). The release notes keep both.
- **New checks.** A new check of the GitOps format (`myrctl validate`) or of the chart is a warning for one minor release before it
  fails. `myrctl validate --strict` turns a warning into an error at once, so run the `myrctl` of the version of your server (see
  [Validate a GitOps repository](../tasks/validate-a-gitops-repository.md)). In 0.x a check that protects a security control can
  fail at once. v0.5.0 does this for two exposure guards of the server chart, which fail at render time and name the value that lifts
  each of them; the other new checks of the chart are warnings in the notes printed by `helm install` first and errors from v0.6.0.
  The "Upgrade notes" of v0.5.0 name all of them.
- **Server N supports updater N and N-1.** The updater of every patch release of the previous minor release performs version
  updates with server N, on hosts (systemd and Windows service) and in container mode. A host that you install or run the installer
  on again from server N gets updater N, because the server serves the installer bundles of its own release only. A patch release
  never breaks this pairing. v0.5.0 tests it on Linux hosts in CI (the scenario `upgrade` of `host-e2e`); Windows and container mode
  are covered by the rule without a test on a host.
- **Outside these rules:** the web UI, log lines, the database schema (it has its own rule, see
  [ADR-0036](../adr/0036-database-schema-compatibility-and-rollback.md) and [Upgrade myriarch](upgrade.md)), development mode and
  experimental components: the executor `gitops-pr` and every component that [Support levels](#support-levels) marks experimental
  (the pairing of server and updater above still applies to Windows hosts).
- **Fixes.** Which versions get fixes is in the [security policy](../../SECURITY.md#supported-versions).
- **The first entries under these rules:** `myriarch.dev/v1alpha1` is renamed to `myriarch.dev/v1beta1` in v0.6.0 without field
  changes, and the manifests in `contrib/legacy-kubernetes-collector` are removed in v0.6.0. Both are announced under "Deprecated"
  in the [changelog](../../CHANGELOG.md).

## Tested platforms

### Hosts

The host test runs on fresh GitHub runners, which are CI hosts created for the run, not real hosts (see [Real hosts](#real-hosts)). It installs a host with the one-command installer of the server (on Linux also with the manual path), enrolls it, rolls out a
configuration and a collector version, and updates the host. It runs in GitHub Actions on every change of the installers and the
updater. On the two Linux runners (amd64 and arm64) the scenario `upgrade` also installs the previous release, runs the installer of the commit over it and checks that the agents stay connected.

| Platform | Architecture | Shell | Level |
|---|---|---|---|
| Ubuntu 24.04 | amd64 | `install-linux.sh` as root, services under systemd | Beta |
| Ubuntu 24.04 | arm64 | `install-linux.sh` as root, services under systemd | Beta |
| Windows Server 2025 | amd64 | `install-windows.ps1` as administrator, in Windows PowerShell 5.1 | Experimental |
| Windows Server 2025 | amd64 | `install-windows.ps1` as administrator, in PowerShell 7 | Experimental |

What the CI hosts cannot show: every run starts on a fresh runner VM, so no host is kept across releases or through a reboot; the
vendor settings are those of the Ubuntu 24.04 and Windows Server 2025 runners, not SELinux enforcing as on the RHEL family; other distributions are not run; and hosts behind a proxy or with a private CA other than the throwaway CA of the test are not tested. The
[protocol for real hosts](#real-hosts) covers the reboot, SELinux enforcing, other distributions and a host kept across releases for Linux; proxies and private CAs are not covered yet.

Windows on ARM64 is not tested; the installer stops with `unsupported_platform` unless you pass the architecture `amd64`
explicitly. The Windows files of v0.1.0, v0.2.0, v0.2.1, v0.3.0, v0.4.0 and v0.4.1 are not Authenticode-signed ([Verify releases](../security/verify-releases.md)).

### Docker Compose

| Setup | Test | Level |
|---|---|---|
| Docker Compose (production) on Ubuntu 24.04, amd64 | The job `first-host` of `host-e2e.yml` runs the commands of [First host in 15 minutes](../getting-started/first-host.md) unchanged: the setup of a release, the GitOps template, and one host in its fleet. It runs nightly against the newest final release (it skips a release that is older than v0.4.0) and for every candidate, started by hand with `release_tag` set. | Beta |

The quickstart file `deploy/compose/quickstart.yaml` is a development server for an evaluation and is not covered by this level.

### Kubernetes

The kind test installs both charts on a kind cluster, checks the installation and installs the production profile of the server chart (`deploy/helm/myriarch/examples/production.yaml`) under the Pod Security level `restricted`. The job `charts` no longer upgrades from v0.1.0; the upgrade is tested by the job `upgrade`. The test runs on two Kubernetes versions, whose node images are pinned in
[`hack/kind/versions.env`](../../hack/kind/versions.env):

| Kubernetes | Node image pin | Test |
|---|---|---|
| v1.37 (newest) | `KIND_NODE_IMAGE` | The kind probe, the chart test and the jobs `quickstart` and `upgrade` |
| v1.36 (previous) | `KIND_NODE_IMAGE_PREVIOUS` | The chart test |

The jobs `quickstart` (the quickstart of the documentation) and `upgrade` (the previous minor release to the commit, with the data compared) run on the newest version only. The pins are the source of truth; the list changes when they change.

## What the results confirm

These lists describe the tests as they are configured. The workflows `e2e-kind.yml` and `host-e2e.yml` pass on the commit of a
release before its tag ([Releasing](../releasing.md#release-a-candidate), step 2); the release notes of a version state the levels that apply to it. A test result is a statement about the
tested platform, not a promise for others: for example, a Kubernetes version between the two, or another Linux distribution,
is expected to work but is not covered.

## Real hosts

A **real host** is a machine, or a virtual machine that is kept between runs, outside CI. It was not created for the run and has the vendor's default security settings, for example SELinux enforcing on the RHEL family. Every run includes a reboot. A virtual machine on a laptop counts; Linux on arm64 under Apple silicon is fine. The GitHub runners of the [host test](#hosts) are fresh CI hosts and do not count.

Linux hosts are in scope for the beta condition in the [roadmap](../../ROADMAP.md#from-alpha-to-beta): the condition holds when the beta candidate passed the protocol on two distributions, one of them from the RHEL family (for example Rocky Linux or AlmaLinux 9) with SELinux enforcing. Windows hosts stay experimental until their files are signed; a run on a real Windows machine is recorded here but is not a condition.

The protocol takes about two hours on one host. A maintainer runs it by hand. Steps 1 to 4 start from a server and an installer of the release that is pinned in `hack/kind/versions.env`; from step 5 on, the server and the installer are those of the version under test:

1. Install with the one-command installer that the server shows under Add host. The installer finishes without an error, the services of `myriarch-updater` and the collector run, and the host appears on the page Agents, connected, with the right attributes.
2. Roll out a configuration through a commit to the GitOps repository and check that the host reports it as applied.
3. Roll out a collector version in two waves with an approval, using the updater, and check that the host reports the new version.
4. Reboot the host. Both services start without a manual step and the host connects again.
5. Upgrade the server to the version under test with the host still attached and check that the host stays connected. Then check the skew: roll out a collector version through the updater of the previous release (server N with updater N-1) and check that the host reports it (see [Compatibility and deprecation](#compatibility-and-deprecation)). Run the installer of the version under test on the host again. The services keep running and a further rollout works.
6. Back up the database as described in [Backup and restore](backup-restore.md), restore it, and check that the host connects again and the page Agents shows it.
7. Uninstall the host with `--uninstall --purge` and check that no service, file, data directory or service user of the installation is left.
8. Search the logs of the host and of the server for the token prefixes in `internal/brand` (`myra_`, `myre_`). The search finds no token.

Each minor version has one run on one Linux host with one of its release candidates, before the final tag. The first host is a RHEL-family 9 (for example Rocky Linux or AlmaLinux) with SELinux enforcing, the next minor version uses Debian or Raspberry Pi OS on arm64, and the two hosts alternate. The beta candidate runs on both hosts.

Record the distribution and its version, the architecture, the SELinux mode, the result of every step with the output of a failed one, and the release or commit under test. Report the run as an "Installation report" issue or in a discussion; the maintainers add a passed run to the table. A report from a tester that covers the protocol counts as a run.

| Date | Version | Host | Result | Notes |
|---|---|---|---|---|
| | | | | |

The run of the 0.4 line follows its final tag v0.4.0; the maintainers made this exception for v0.4.0 only. The run is due once per
minor version, so it covers the 0.4 line with its newest release, on a RHEL-family 9 host with SELinux enforcing. A failure is fixed
in the next release from `main` ([ADR-0054](../adr/0054-fixes-ship-in-the-next-release-from-main.md)), and the row of the run
replaces this paragraph.

## Related

- [Connect a host](../tasks/connect-a-host.md): the installers and the platforms they support.
- [Install with Helm](install-helm.md) and [Install the collector with Helm](install-collector-helm.md).
- [Upgrade from v0.1.0 to v0.2.0](upgrade-to-v0-2-0.md).
- [Roadmap](../../ROADMAP.md): what comes next and what has to hold before the project as a whole is beta.
