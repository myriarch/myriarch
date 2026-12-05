---
title: "Support levels and tested platforms"
weight: 27
description: "The support level of every component in v0.3.0 and the platforms of the automated tests: Linux and Windows hosts, and two Kubernetes versions on kind."
---

This page says what the project supports in v0.3.0 and on which platforms its automated tests run. A platform that is not
listed may work; the project has not tested it.

## Support levels

Myriarch as a whole is **alpha**. The level of a single component can be higher.

| Component | Level |
|---|---|
| `myriarchd` and the web UI | Alpha |
| Server Helm chart `deploy/helm/myriarch` | Beta |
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
([ADR-0021](../adr/0021-publication-gates-and-v0-1-0-scope.md)). v0.2.0 raises the server chart to beta, and v0.3.0 adds the `gitops-pr` executor as experimental.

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

Windows on ARM64 is not tested; the installer stops with `unsupported_platform` unless you pass the architecture `amd64`
explicitly. The Windows files of v0.1.0, v0.2.0, v0.2.1 and v0.3.0 are not Authenticode-signed ([Verify releases](../security/verify-releases.md)).

### Kubernetes

The kind test installs both charts from the packaged archives on a kind cluster, checks the installation and runs the upgrade
from the chart of the tag v0.1.0. It runs on two Kubernetes versions, whose node images are pinned in
[`hack/kind/versions.env`](../../hack/kind/versions.env):

| Kubernetes | Node image pin | Test |
|---|---|---|
| v1.37 (newest) | `KIND_NODE_IMAGE` | The kind probe, the chart test and the jobs `quickstart` and `upgrade` |
| v1.36 (previous) | `KIND_NODE_IMAGE_PREVIOUS` | The chart test |

The jobs `quickstart` (the quickstart of the documentation) and `upgrade` (the previous minor release to the commit, with the data compared) run on the newest version only. The pins are the source of truth; the list changes when they change.

## What the results confirm

These lists describe the tests as they are configured. The workflows `e2e-kind.yml` and `host-e2e.yml` passed on the tagged
commit of v0.3.0 before the release; the release notes of a version state the levels that apply to it. A test result is a statement about the
tested platform, not a promise for others: for example, a Kubernetes version between the two, or another Linux distribution,
is expected to work but is not covered.

## Real hosts

A **real host** is a machine, or a virtual machine that is kept between runs, outside CI. It was not created for the run and has the vendor's default security settings, for example SELinux enforcing on the RHEL family. Every run includes a reboot. A virtual machine on a laptop counts; Linux on arm64 under Apple silicon is fine. The GitHub runners of the [host test](#hosts) are fresh CI hosts and do not count.

Linux hosts are in scope for the beta condition in the [roadmap](../../ROADMAP.md#from-alpha-to-beta): the condition holds when the beta candidate passed the protocol on two distributions, one of them from the RHEL family (for example Rocky Linux or AlmaLinux 9) with SELinux enforcing. Windows hosts stay experimental until their files are signed; a run on a real Windows machine is recorded here but is not a condition.

The protocol takes about two hours on one host. A maintainer runs it by hand:

1. Install with the one-command installer that the server shows under Add host. The installer finishes without an error, and the services of `myriarch-updater` and the collector run.
2. Register: the host appears in the inventory, connected, with the right attributes.
3. Roll out a configuration through a commit to the GitOps repository and check that the host reports it as applied.
4. Update the collector version with the updater, through a version rollout, and check the reported version.
5. Break an update on purpose (for example an artifact with a wrong checksum) and check that the host rolls back and reports the old version.
6. Reboot the host. Both services start without a manual step and the host connects again.
7. Upgrade the server to the version under test with the host still attached, and check that the host stays connected and a further rollout works.
8. Uninstall the host with the uninstall command, and check that no service, file or user of the installation is left.

Record the distribution and its version, the architecture, the SELinux mode, the result of every step with the output of a failed one, and the release or commit under test. Report the run as an "Installation report" issue or in a discussion; the maintainers add a passed run to the table. A report from a tester that covers the protocol counts as a run.

| Date | Version | Host | Result | Notes |
|---|---|---|---|---|
| | | | | |

## Related

- [Connect a host](../tasks/connect-a-host.md): the installers and the platforms they support.
- [Install with Helm](install-helm.md) and [Install the collector with Helm](install-collector-helm.md).
- [Upgrade from v0.1.0 to v0.2.0](upgrade-to-v0-2-0.md).
- [Roadmap](../../ROADMAP.md): what comes next and what has to hold before the project as a whole is beta.
