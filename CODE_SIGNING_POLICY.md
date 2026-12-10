# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

**Status.** The project has applied to the open source program of the SignPath Foundation. Until the first signed release, the
Windows files of a release are not Authenticode-signed, and the release notes say so
([ADR-0034](docs/adr/0034-authenticode-signing-of-windows-release-artifacts.md)).

## What is signed

From the first signed release on, these Windows files of a release are signed: the host agent `myriarch-updater.exe` and the
command line tool `myrctl.exe` for amd64 and arm64, and the PowerShell scripts `install-windows.ps1` and
`Set-ServiceEnvironment.ps1`. Windows then shows "SignPath Foundation" as their publisher. The project signs only files that it
builds from its own repository. The OpenTelemetry Collector and the OpAMP Supervisor that the installers download are files of the
upstream projects, and this project does not sign them.

The Authenticode signature adds to the keyless Sigstore signature of `checksums.txt`, which stays the way to verify every release
file ([verify releases](docs/security/verify-releases.md)).

## How a release is signed

This section describes the process from the first signed release on.

- Only the release workflow of the repository builds the files, on GitHub-hosted runners, for a pushed `v*` tag. A repository
  ruleset limits who can create such a tag ([releasing](docs/releasing.md)).
- For each signing request, SignPath checks that the files come from that workflow run of this repository (origin verification).
- A maintainer approves every signing request in SignPath, in addition to the two approvals of the release workflow in GitHub.
- Before a release is published, the release workflow checks each signature: signer and timestamp, and for the
  executables product name and file version.

## Roles

These roles apply from the first signed release on. The people who hold them are the maintainers listed in
[Maintainers](MAINTAINERS.md); [Governance](GOVERNANCE.md) describes how a maintainer is added or removed.

- **Authors:** the maintainers. They may change the code without a further review.
- **Reviewers:** the maintainers. A maintainer reviews every pull request of someone who is not a maintainer, including the pull
  requests of Dependabot and of the machine account of the project, before it is merged ([contributing](CONTRIBUTING.md)). The
  review covers build scripts and workflows.
- **Approvers:** the maintainers. One of them approves each signing request.

While the project has only one maintainer, that person holds all three roles. Every team member must use multi-factor
authentication for GitHub and for SignPath.

## Privacy

This program will not transfer any information to other networked systems unless specifically requested by the user or the person
installing or operating it.

Installing and configuring the software requests the following connections. Some of them are defaults, and the person installing or
operating the software can redirect or turn off each one as described in
[Network and firewall](docs/operations/network-and-firewall.md):

- `myriarch-updater` connects to the Myriarch server that the operator configures (OpAMP, and the downloads of updates).
- The installers connect to that server or, on the manual path without `--server` (Windows `-Server`), to `github.com` and its
  release hosts or to a mirror that the operator names.
- To verify signatures, the installers (through `cosign` or `myriarch-updater verify-bundle`), `myriarch-updater` and the server
  (unless `artifacts.verify.trustedRootFile` is set) fetch the public Sigstore trusted root from `tuf-repo-cdn.sigstore.dev` by
  default. A trusted root file that the operator installs (`--trusted-root`, `-TrustedRoot`) replaces that fetch. The request carries
  only what every download carries, such as the address of the host, and no data about the user or the managed systems.
- The server, which the operator runs on Linux, in Compose or in Kubernetes and which is not part of the signed files, asks GitHub
  for new collector releases by default (the release tracker, setting `releases.enabled`, once an hour) and downloads collector
  archives and installer bundles from GitHub or from a mirror.

Myriarch sends no telemetry, usage statistics or crash reports, to the project or to anyone else, and `myrctl validate` and
`myrctl render` read local files and make no network connections.

[Network and firewall](docs/operations/network-and-firewall.md) lists every connection with its settings. GitHub and the Sigstore
public-good instance have their own privacy policies: the
[GitHub General Privacy Statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement) and the
[Privacy Policy of LF Projects, LLC](https://lfprojects.org/policies/privacy-policy/), the host of the Sigstore service. The website
myriarch.dev is described in [Privacy](website/content/legal/privacy.md).

## Report a problem

Report a signed file that breaks this policy or the terms of the SignPath Foundation to <support@signpath.io>, and a vulnerability
as described in the [security policy](SECURITY.md).
