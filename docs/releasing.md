---
title: "Releasing"
weight: 110
description: "How to release Myriarch: the VERSION file, the release workflow and its two approvals, release candidates, re-runs and one-time maintainer settings."
---

This page is for maintainers who prepare and tag a release. It describes how the version is kept in one place, how the release
workflow turns a tag into a signed, verified and immutable release, what you do for a release candidate and for a final
release, and what to do when a job fails. The local gates are in the [development guide](development.md#gates). How users
check a release is in [Verify releases](security/verify-releases.md). The decision behind the workflow is
[ADR-0035](adr/0035-release-workflow-with-keyless-signing-and-verification-before-publication.md).

## Versioning

Myriarch uses [semantic versioning](https://semver.org/) in two forms only: `X.Y.Z` for a final release and `X.Y.Z-rc.N` for a
release candidate. Numbers have no leading zeros, and the rc number starts at 1. Tags are the version with a leading `v`
(`v0.1.0-rc.1`, `v0.1.0`). Other forms (`-beta.1`, `-rc.0`, `+build`) are not release tags.

### One version source

The file `VERSION` at the repository root holds the version without the leading `v`, for example `0.1.0-rc.1`. Between releases it
names the last release; the pull request that prepares the next one sets it to the next tag. Each release candidate bumps it in the
pull request that carries the fixes for the previous candidate, and the pull request that prepares a final release sets it to `X.Y.Z`.

Every other place that states the product version is a copy of `VERSION`:

| Copy | What it is |
|---|---|
| `deploy/helm/myriarch/Chart.yaml`, `version` | Version of the Helm chart in the repository. The release workflow packages the chart with `--version` and `--app-version` set to the tag without `v`, so the published OCI chart always has the version of the release. |
| `deploy/helm/myriarch/Chart.yaml`, `appVersion` | Default image tag of the chart (`image.tag` is empty by default). |
| `deploy/helm/myriarch-collector/Chart.yaml`, `version` and `appVersion` | Version of the collector chart and default tag of the updater image. |
| `api/openapi.yaml`, `info.version` | Contract version of the REST API. It equals the release version. |
| `web/package.json`, `version` | Version of the web UI package. |
| `gitops-template/.gitlab-ci.yml`, `MYRCTL_IMAGE` | Tag of the placeholder `myrctl` image in the GitOps template (the project publishes no `myrctl` image; you build it from the `myrctl` release archive). |
| `deploy/compose/quickstart.yaml`, `x-image` | Default image tag of the Compose quickstart (`QUICKSTART_IMAGE` replaces the whole image). |

The list lives in `ci/version-copies.py`. The binaries do not have a copy: they receive the version from the tag at build time.

Change the version with one command and commit the result:

```bash
scripts/set-version.sh 0.1.0-rc.2
```

The script accepts only `X.Y.Z` or `X.Y.Z-rc.N`. It writes `VERSION` and all copies, then runs `make docs-gen` and
`pnpm gen:api` in `web/`, so the generated REST reference (`docs/reference/api/`) and the web UI types stay in step. It needs
Go, Node.js and pnpm with the dependencies of `web/` installed.

`ci/check-versions.sh` fails when `VERSION` is not a valid version or a copy differs from it. It is part of `ci/check.sh`, so
every pull request runs it, and the tag guard runs it again on the tagged commit. A failure names the file and tells you to run
`scripts/set-version.sh`.

The same script runs `ci/check-stale-versions.py`, which fails when a text still promises a release that exists: "planned for" or
"until" a version up to `VERSION` (for a release candidate, below its `X.Y.Z`, because that release is still ahead). It is part of
the same pull request check, so the pull request "Prepare vX.Y.Z" cannot be merged while such a sentence is left (see [Review the
texts before every tag](#review-the-texts-before-every-tag), step 6). `scripts/set-version.sh` runs the check last: when it reports
a sentence, the script ends with exit status 1 although `VERSION` and all copies are written. Reword the sentences and run
`ci/check-versions.sh` again. `ci/tests/stale-versions-test.sh` tests the check.

### Release candidates and the final release

- A release candidate is published as a GitHub **pre-release**. A final release is a normal release and is marked as the latest
  release; its notes carry the support statement for the alpha phase.
- A published tag is never moved or reused. A defect found in `v0.1.0-rc.1` is fixed in a pull request that also sets `VERSION`
  to `0.1.0-rc.2`, and the next tag is `v0.1.0-rc.2`. A defect in a final release is fixed in the next release from main ([ADR-0054](adr/0054-fixes-ship-in-the-next-release-from-main.md)).
- The pull request that prepares a final release sets `VERSION` to `X.Y.Z`, turns the "Unreleased" section of `CHANGELOG.md`
  into the heading `## [X.Y.Z] - YYYY-MM-DD` and checks `deploy/release/windows-signing.env` (see [Tag guard](#tag-guard)).

### Image tags

The container images carry the version without the `v`:

| Tag pushed | Image tags |
|---|---|
| `v0.1.0-rc.2` | `0.1.0-rc.2` |
| `v0.1.0` | `0.1.0` and `0.1` |

There is no `latest` tag while the major version is 0. Pin a version or, better, a digest.

## Tag guard

`ci/release/guard.sh` runs as the first step of the job `guard`, the first job of the release workflow. It reads the tag, the
commit, the repository, the API URL and the token from environment variables, matches each
value as a whole (a value with a newline or another control character is refused), never prints the token, and refuses a
release with one clear message per cause. It checks, in this order:

1. The tag name is `vX.Y.Z` or `vX.Y.Z-rc.N` without leading zeros, and the commit is a full SHA.
2. The tag is an annotated tag. The guard fetches the tag object from `origin` again, because a checkout can turn an annotated
   tag into a lightweight one.
3. The tag points at the commit that the run was started for, the checkout is at that commit and has no changes.
4. The commit is on `origin/main`: a release is built only from merged history.
5. `VERSION` equals the tag without the `v`, and every copy equals `VERSION` (`ci/check-versions.sh`).
6. A final tag has a heading `## [X.Y.Z] - YYYY-MM-DD` with a valid date in `CHANGELOG.md` (a heading inside a code block or
   an HTML comment does not count), the section under it has at least one list item, and the "Unreleased" section has none
   left. An rc tag needs at least one list item in the "Unreleased" section; prose and comments are no entries.
7. The Windows signing rule holds (below).
8. The check run `ci-ok` of GitHub Actions exists for the commit and has finished with `success`. The guard asks the GitHub REST
   API with `curl`; the token needs only `checks: read` for this call. Any API error, an unexpected answer or a check run from another app
   refuses the release (fail closed).
9. Every commit since the previous published release (the whole history while no release is published) passes `ci/check-commit-provenance.sh`:
   a `Signed-off-by:` line that matches the author (or the squash merge of a pull request whose commits all have one), or the squash merge of a pull request of the project's machine account, or a
   Dependabot commit that GitHub confirms, or a commit recorded in `ci/provenance-exceptions.txt`
   ([ADR-0049](adr/0049-sign-off-for-the-project-machine-account.md)). The check needs no secret and uses the token of the run;
   without a token the role of a reviewer with a non-public membership cannot be determined and the check fails closed. A tag without a GitHub release, such as one the guard refused,
   does not move the start of the range; the guard asks the API for the release of each tag it meets. The token of the guard job has `contents: read`, `checks: read` and `pull-requests: read`. A commit that fails is named, and
   the release is refused.

The checks that need no network run first, and the API calls come last. After the guard, `ci/release/meta.sh` derives the outputs
that every later job uses (version, kind, pre-release flag, `latest` flag, image tags, the previous tag for the generated notes
and the Windows signing settings), and refuses a run whose `GITHUB_WORKFLOW_REF` is not
`myriarch/myriarch/.github/workflows/release.yml@refs/tags/<tag>`: a renamed workflow file or a call through a reusable workflow
would sign with another identity (see [Never](#never)).

### Windows signing rule

`deploy/release/windows-signing.env` holds two settings that the guard reads as data:

- `WINDOWS_SIGNING` is `off`, `signpath` or `kms`. Any other value fails closed.
- `WINDOWS_UNSIGNED_FINAL_TAG` is empty or names one final tag, for example `v0.2.0`.

Release candidates may use `off`. A final tag with `WINDOWS_SIGNING=off` passes only when `WINDOWS_UNSIGNED_FINAL_TAG` is exactly
that tag; an empty value, another tag or a pattern fails. A final tag with `signpath` or `kms` needs no exception. The exception
is therefore a reviewed change in the pull request that prepares the release, it covers one tag, and the next final release
needs signing or a new reviewed exception. The release notes of a release under the exception show an "unsigned" banner.

### Run the guard locally

The guard needs a checkout of the tag with `origin` as the remote that has the tag and `main`, and a token. The test suite
`ci/tests/versions-test.sh` runs it against temporary repositories and a stub of the API:

```bash
ci/tests/versions-test.sh
```

## Release build

The release build (`deploy/release/goreleaser.yaml`) turns a tagged commit into the archives, the bare updater binaries, one SBOM
per archive and one for the web UI, and `checksums.txt`. It holds no signing key and publishes nothing: the release workflow
signs keyless, and the Windows files get their Authenticode signature through a hook in stages (`MYRIARCH_WINDOWS_STAGE`), whose
mode comes from `deploy/release/windows-signing.env` (see [Windows signing rule](#windows-signing-rule) and
[ADR-0034](adr/0034-authenticode-signing-of-windows-release-artifacts.md)).

[`deploy/release/README.md`](../deploy/release/README.md) is the reference for the build: the assets and the contents of
`checksums.txt`, the stages `off`, `collect` and `apply`, the contract of the signing hook (`ci/release/windows-sign-hook.sh`),
the acceptance check of signed files, the release notes template and the commands. Two commands run the build locally:

```bash
make release-snapshot     # unsigned snapshot of the whole matrix
make release-rehearsal    # the path of a release in a snapshot, with a throwaway signing CA
```

## The release workflow

`.github/workflows/release.yml` runs when a tag `v*` is pushed, and only then. It builds the files, signs and attests them,
pushes the two images and the two Helm charts (the server chart and the collector chart, both signed like the images) by digest, creates a **draft** release, verifies everything with the commands that users run, and publishes
only after you approved a second time. The release becomes immutable on publication. After that, smoke jobs download and install
the release the way a user does.

| Job | What it does | Approval |
|---|---|---|
| `guard` | Tag guard and `meta.sh` (above); the outputs of all later jobs. | |
| `signing-tools` | Builds cosign, crane, gh and helm (and cosign, crane for other platforms) once from `ci/tools` on a runner of its own, before anything else is installed or run there; no cache. The only tools the privileged jobs execute. | |
| `build-tools` | Builds goreleaser, syft, yq, go-winres and osslsigncode once from `ci/tools`; no cache. Only jobs with `contents: read` execute them. | |
| `ui` | Builds the web UI (the only job with Node.js) and runs the release dependency and license gates. | |
| `build-windows` | `goreleaser build` of the Windows targets in stage `collect`. | |
| `sign-windows` | Runs the Windows signing hook (mode `off` in v0.1.0, v0.2.0, v0.2.1, v0.3.0, v0.4.0 and v0.4.1). | **Gate 1** |
| `package` | `goreleaser release --skip=publish` in stage `apply`, then stages the 40 release files. | |
| `images` | Builds the OCI layouts of both images from the release archives and their SBOMs. | |
| `sign-blobs` | Signs `checksums.txt` keyless and attests the build provenance of its 39 files. | |
| `push-images` | Pushes both images by digest (no release tags), signs them and attaches provenance and SBOM attestations. | |
| `chart` | Packages the server chart with the digest of the server image written into `image.digest` and the collector chart with the digest of the updater image written into `images.updater.digest` (`ci/release/chart-package.sh`; chart version = app version = the tag without `v`; the two upstream images of the collector chart stay at the pins of `ci/versions.env`), points the relative links of each README to the files of the tag ([Artifact Hub](#artifact-hub)), marks a candidate with `artifacthub.io/prerelease` (same section), checks the renderings, and turns each package into an OCI layout (exactly what `helm push` writes). It holds `contents: read` only and hands the layout on as an artifact. | |
| `push-chart` | Pushes the layouts to `ghcr.io/myriarch/charts/myriarch` and `ghcr.io/myriarch/charts/myriarch-collector` by digest, without a tag, signs each keyless and attaches the provenance attestation, one chart after the other. It runs after `push-images`. The version tags of the charts are set by `finalize`, like the tags of the images. | |
| `draft` | Renders the release notes and creates the draft release with 42 assets. It holds `contents: write` and runs before gate 2. | |
| `verify` | Verifies signatures, provenance and images, and the files from which the draft was created (not the draft itself); writes the verified manifest and a summary. | |
| `verify-images` | Runs both images on amd64 and arm64. | |
| `verify-chart` | Verifies the pushed chart by digest: that the version tag does not exist yet (or, in a re-run after `finalize`, points at this digest), the chart layer (every image of the `helm template` renderings is the image of this run that the chart references: the server image, or for the collector chart the updater image and the two upstream pins; the README has no relative link), the signature and the provenance, for both charts. | |
| `verify-windows` | Checks version resources and Authenticode state of the Windows files on a Windows runner. | |
| `finalize` | Binds the draft to the verified files (GitHub's asset digests), checks that the tag still points at the tagged commit and that all four packages (both images and both charts) are public, tags the images and the charts (`X.Y.Z[-rc.N]`), reads the draft again directly before it publishes, publishes the release, compares the published release with the verified files once more and checks that it is immutable. | **Gate 2** |
| `smoke-assets`, `smoke-linux`, `smoke-windows`, `smoke-kind` | Anonymous downloads and verification, installers on amd64 and arm64, Windows staging, `docker run`, the Helm chart on kind. | |

Rules that hold for all of it:

- **The signing identity is frozen.** Every installed verifier checks `https://github.com/myriarch/myriarch/.github/workflows/release.yml@refs/tags/v*`.
  The file `release.yml` is never renamed, and signing never moves into a reusable workflow or another workflow
  ([ADR-0035](adr/0035-release-workflow-with-keyless-signing-and-verification-before-publication.md), point 10).
- **Build code never meets a privilege.** Rule R13 of `ci/check-workflows.py` keeps Go, Node.js, pnpm, goreleaser and make out of
  jobs with a write scope, `id-token`, `attestations` or an environment ([Security rules of the workflows](development.md#security-rules-of-the-workflows)).
  Privileged jobs run only the scripts in `ci/release/`.
- **Artifacts between jobs** are tar files, downloaded by artifact ID and checked against the SHA-256 that the producing job
  reported. They are kept **one day**. This matters for gate 2 (below).
- **Two approvals.** In the release workflow, exactly the jobs `sign-windows` and `finalize` use the environment `release`. The only other job
  with that environment is `publish` of `.github/workflows/artifacthub.yml` ([Artifact Hub](#artifact-hub)). Each of the two asks for its own approval.
  A gate is passed once per run, not once per attempt (see [Re-runs](#rc-numbering-and-re-runs)), and only `finalize` is stopped
  by gate 2: the job `draft` holds `contents: write` without the environment and runs before it.
- **The release workflow uses no secrets.** The jobs use `GITHUB_TOKEN` and the OIDC token of the run.

## Before the first release

These settings are made by a maintainer in GitHub, once. The workflow cannot check most of them, and an agent never changes them.

1. **Release immutability.** Enable it for the organization (organization settings, Repository, General, Releases, "All
   repositories") or for the repository before you tag the first candidate. It applies **only to releases published after you
   enable it**, and the job token cannot read the setting, so `finalize` detects a missing setting only after it published
   (`release_not_immutable`).
2. **Environment `release`.** You are the required reviewer. Switch "Prevent self-review" off while you are the only reviewer.
   Administrators cannot bypass the protection rules. Deployment tags: `v*` only. No wait timer. The environment holds no secret.
3. **Tag ruleset and Actions policy.** Only you create `v*` tags; they cannot be updated or deleted. `GITHUB_TOKEN` is read-only
   by default, actions must be pinned to a full SHA, the allowed actions are the GitHub-owned ones plus `ossf/scorecard-action@*`,
   and Actions cannot create or approve pull requests.
4. **Packages.** The organization allows public packages. Do not create `ghcr.io/myriarch/myriarch`,
   `ghcr.io/myriarch/myriarch-updater` or the charts below `ghcr.io/myriarch/charts/` by hand: the first push of the first candidate creates them, and linking them to the
   repository happens through the image label `org.opencontainers.image.source`.
5. **A second owner** of the organization exists for emergencies ([ADR-0029](adr/0029-host-under-the-myriarch-organization.md)).
   Until a second person can approve gate 2, the two gates are a review step by one person.

### First candidate: what to observe

Three things cannot be tested before the first candidate, and the first candidate is where they are settled. Record the result in
the pull request of [After every publication](#after-every-publication), or in a follow-up pull request if the re-run has not
been observed yet.

1. **Run the kind smoke test once before you tag.** `smoke-kind` runs only after publication, where a failure can only be fixed
   forward, and no job of `ci.yml` or of the release workflow runs the probe before the tag (`e2e-kind.yml` runs `make kind-probe`
   every night, outside `ci-ok`, and it is no gate of the release). Run `make kind-probe` on a machine with a container runtime (the
   same cluster configuration and chart) or read the last green run of `e2e-kind.yml` on the commit, and fix what it finds before the
   tag. `ci/release/smoke.sh kind` is not a substitute: it always installs the published image of the tag, which does not exist before
   the tag.
2. **Observe re-run approvals.** After the first candidate went through gate 2, re-run one failed or completed job on a throw-away
   candidate if you can, and write down whether "Re-run failed jobs" asks for gate 1 or gate 2 again. The runbook and the security
   model state the safe reading (no new approval for the privileged jobs before `finalize`) until you have observed it.
3. **Read the `smoke-windows` log for the ACL of `cosign.exe`.** The job sets the owner and the ACL of the directory that holds
   `cosign.exe` with `icacls` (best effort) so that `Test-AdminOnlyDirectory` of the installer accepts it. Neither the `icacls`
   calls nor that function have run on a Windows runner before the first publication, and no CI row tests them. If the log shows
   the warning `icacls could not set the owner and the ACL` or the installer stops with `directory_unsafe`, fix it forward and
   add a Windows CI step that creates an administrator-only and a user-writable directory and runs the real function on both.

The first published candidate is `v0.1.0-rc.3` (`v0.1.0-rc.1` and `v0.1.0-rc.2` stopped before the publication). Its results:

- **Kind:** `make kind-probe` passed before the first tag, and `smoke-kind` passed on `v0.1.0-rc.3`.
- **Re-run approvals:** "Re-run failed jobs" after gate 2 re-ran only the failed row of `smoke-linux` (HTTP 504 errors of
  downloads from github.com during a GitHub incident) and asked for no approval. No job of the environment `release` ran again,
  so whether `finalize` asks for gate 2 again after an approved attempt is still open, and the safe reading stays.
- **The directory of `cosign.exe`:** `smoke-windows` logged no `icacls` warning, and the installer accepted
  `C:\Program Files\cosign` on the Windows runner (`Test-AdminOnlyDirectory` runs on Windows in staging mode too). The refusal
  of a directory that unprivileged accounts can write is still tested only with test doubles.

## Release a candidate

Every candidate, the first one included, goes through these steps. A candidate is a GitHub pre-release and never the latest
release.

1. **Prepare.** Open a pull request that runs `scripts/set-version.sh X.Y.Z-rc.N` (see [One version source](#one-version-source))
   and has the entries of the candidate under "Unreleased" in `CHANGELOG.md`. In the same pull request, or one merged before it,
   do the [review of the texts](#review-the-texts-before-every-tag): the archives cannot be corrected after the tag. Before you
   squash-merge it, check the contents of the release:
   - **Changelog.** Every change stands once, in its section. The sections are, in this order, "Upgrade notes", "Added", "Changed",
     "Deprecated", "Removed", "Fixed" and "Security" ([rules](operations/tested-platforms.md#compatibility-and-deprecation)).
     Changes to a security control are named under "Security". The upgrade
     notes come first and agree with the page that describes the upgrade from the last final release (for v0.2.0 that is
     `docs/operations/upgrade-to-v0-2-0.md`): the migrations, the new and changed settings, the chart values and the installers. The
     notes of the release are rendered from this section, so what is not in it is not in the release. If the section has more than
     60,000 characters, the notes keep only its "Upgrade notes", "Deprecated", "Removed" and "Security" subsections and link to
     `CHANGELOG.md` for the rest (to `CHANGELOG.md` alone if those are missing or too long as well), so these four stay complete and
     short enough. The notes turn the relative links of the section (paths from the repository root) into links to the files of the
     tag, so write them as in `CHANGELOG.md`; a link to a path that does not exist stops the notes.
   - **Charts.** `Chart.yaml` of both charts (`deploy/helm/myriarch`, `deploy/helm/myriarch-collector`) has the version of `VERSION`,
     and `make check-local` renders both with their schemas. The release packages the charts; it does not take them from the
     repository as they are.
   - **Windows signing.** `deploy/release/windows-signing.env` says what you expect (see [Windows signing rule](#windows-signing-rule)):
     `off` is allowed for a candidate.
   - **Entries in `changelog.d/`.** Fold every file into the section "Unreleased" (a candidate) or into the new
     section `## [X.Y.Z]` (a final release), and delete the files in the same pull request.
   - **Trust store.** Raise `golang.org/x/crypto/x509roots/fallback` as [Dependency updates](development.md#dependency-updates) says
     (`go list -m -u golang.org/x/crypto/x509roots/fallback`, `go get golang.org/x/crypto/x509roots/fallback@latest`, `go mod tidy`,
   `make notices`), or say in the pull request that it is already the newest.
2. **Wait for `ci-ok`** on the merge commit of `main`. The guard refuses a commit without it. `ci-ok` does not contain the two
   workflows that need real machines. They do not run on a push to `main` (only on pull requests that touch their paths, on a
   schedule and by hand), so after the merge start both by hand (`workflow_dispatch` on `main`; for `host-e2e` leave `release_tag`
   empty, for `e2e-kind` leave the input `skip` empty), or use a scheduled run that ran on the merge commit. The upgrade tests start
   from the release pinned in `hack/kind/versions.env`; check that pin before you start them:
   - `host-e2e`: the installers, the updater and the services on fresh Ubuntu 24.04 runners (amd64 and arm64) and on Windows Server 2025
     (Windows PowerShell 5.1 and PowerShell 7). The scenario `one-command` runs everywhere; `manual` runs on Linux only; the scenario
     `upgrade` (Linux) upgrades a host that was installed with the release pinned in `hack/kind/versions.env`, using the bundle of
     the commit.
   - `e2e-kind`: the probe of `hack/kind`, and from v0.2.0 the job `charts` (both charts on two Kubernetes versions: the install with
     the production profile and the uninstall) and the job `quickstart` (the Kubernetes
     Quickstart from a checkout), and from v0.3.0 the job `upgrade` (the upgrade from the release pinned in `hack/kind/versions.env`
     with `hack/kind/upgrade.sh`).
   A red row here is fixed before the tag: the smoke jobs after the publication cannot undo a release.
3. **Tag** the merge commit with an annotated tag and push it:

   ```bash
   git tag -a vX.Y.Z-rc.N -m vX.Y.Z-rc.N <merge-commit-sha>      # -s instead of -a when you have a signing key
   git push origin vX.Y.Z-rc.N
   ```

4. **Approve gate 1** (`sign-windows`) in the run of the workflow `release`. Nothing is signed or pushed to a registry before
   you do.
5. **Review the draft.** When `draft`, `verify`, `verify-images` and `verify-windows` are green, open the draft release and the
   summary of the job `verify`, and check:
   - the draft has 42 assets and the pre-release flag (a candidate) is set. `verify` checked the files and images from which the
     draft was created, not the draft: the count is yours to check, and `finalize` binds the draft to the verified files by
     their digests;
   - the notes show the expected banners (the release candidate banner; the unsigned banner while `WINDOWS_SIGNING=off`) and
     the right changes section (the "Upgrade notes", "Deprecated", "Removed" and "Security" subsections of "Unreleased", and a link
     to `CHANGELOG.md` for the rest when the section is longer than 60,000 characters);
   - the digests of both images in the notes equal the digests in the summary of `verify`;
   - both charts, `ghcr.io/myriarch/charts/myriarch` and `ghcr.io/myriarch/charts/myriarch-collector`, passed `verify-chart` (the job
     is green for each of them). They are pushed by digest and get their version tag only in `finalize`, so the version tag must not
     exist yet. Their digests are the ones you check again after the publication (step 8);
   - the summary names the identity `https://github.com/myriarch/myriarch/.github/workflows/release.yml@refs/tags/vX.Y.Z-rc.N`
     and the commit you tagged.
6. **First release of a package only: make it public.** After `push-images` and `push-chart` of the first release that publishes
   a package and before gate 2, an organization owner opens each new package (organization `myriarch`, Packages: `myriarch` and
   `myriarch-updater` since v0.1.0, and `charts/myriarch` and `charts/myriarch-collector`, the charts, which exist from v0.2.0 on;
   v0.2.0 is therefore the release for which this step is needed, for the two charts), then
   Package settings, "Danger Zone", "Change visibility", Public. This **cannot be undone**. While you are there, check that the
   package is connected to the repository `myriarch/myriarch` and that the repository has Write access in "Manage Actions access".
   `finalize` fails with `ghcr_not_public` until all are public.
7. **Approve gate 2** (`finalize`) **within 24 hours of the start of the run**, because the artifacts expire after one day (see
   [Re-runs](#rc-numbering-and-re-runs)). `finalize` tags the images and the charts, publishes the release, and checks that GitHub made it
   immutable.
8. **Check the smoke jobs** (`smoke-assets`, `smoke-linux`, `smoke-windows`, `smoke-kind`). They run after publication. A failure
   here is fixed forward (see [When something fails](#when-something-fails)). Then check the two charts as a user does, on a machine
   without credentials: for each chart, `crane digest` of the version tag, `cosign verify` and `gh attestation verify` of that digest
   with the identity of the tag, as in [Verify releases](security/verify-releases.md#verify-the-helm-chart); the version tag is
   `X.Y.Z-rc.N` (no `v`), and the chart version and `appVersion` equal it.
9. **Test the published release on fresh CI hosts.** In Actions, run the workflow `host-e2e` by hand (`workflow_dispatch`, branch `main`)
   with `release_tag` set to the tag. It runs the scenario `one-command` and, on Linux, the scenario `upgrade` from the release
   pinned in `hack/kind/versions.env` to the tag. The scenario `one-command` verifies the `checksums.txt` of the release keyless
   and installs from the published installer bundle of the release, on Ubuntu 24.04 (amd64 and arm64) and on Windows Server 2025 in
   both PowerShell versions. The same run executes the job `first-host`, which runs the commands of [First host in 15 minutes](getting-started/first-host.md)
   against the production Compose setup of the tag; it is the only running test of that setup and must pass on the candidate. A green run is the acceptance of the candidate on fresh CI hosts, which are throwaway runner VMs and not real hosts; a red one is
   fixed forward in the next candidate. The run proves the bundle of the release, which the run of step 2 (a bundle built from the commit) cannot.
10. **Publish the metadata of each chart on Artifact Hub** when the board wants the repository listed or verified: follow
    [Artifact Hub](#artifact-hub), once per chart (`myriarch`, `myriarch-collector`). It needs the published chart and runs on the tag.
11. **Once per minor version, with one of its candidates and before the final tag: run it on real hosts.** Follow the eight steps of the protocol in
    [Real hosts](operations/tested-platforms.md#real-hosts) on real Linux hosts. Steps 1 to 4 start from a server and an installer of
    the release pinned in `hack/kind/versions.env`; from step 5 on, the server and the installer are those of the candidate. The
    section says which distributions the beta condition needs. A run on a real Windows machine is recorded but is not a condition. A
    failure is fixed forward in the next candidate.
12. **Update the status** in a pull request after the publication, see [After every publication](#after-every-publication), and
    decide about the [release post](#release-post).

## Release a final version

A final release is a normal release and is marked as the latest release when it is the highest final tag. Its image tags are
`X.Y.Z` and the moving `X.Y` (which moves only forward; `latest` is never set while the major version is 0).

1. Open the pull request "Prepare vX.Y.Z". It, or one merged before it, also holds the checks of step 1 of
   [Release a candidate](#release-a-candidate) and the [review of the texts](#review-the-texts-before-every-tag). It runs
   `scripts/set-version.sh X.Y.Z` and adds the heading `## [X.Y.Z] - YYYY-MM-DD` in
   `CHANGELOG.md` with an empty "Unreleased" section above it, and, **only for a reviewed exception**, `WINDOWS_UNSIGNED_FINAL_TAG`
   in `deploy/release/windows-signing.env` (see [Windows signing rule](#windows-signing-rule)). Remove the exception again in the
   next pull request after the release.
   The same pull request turns the texts that describe the phase before the final release into texts for the final one: the
   status sentence at the top of `README.md`, "Supported versions" in `SECURITY.md` and the first paragraph of "Unreleased" in
   `CHANGELOG.md` (before v0.1.0, all three said that v0.1.0 is published first as release candidates). `README.md` and
   `CHANGELOG.md` are in the archives, so they change before the tag, not after it.
2. **Windows signing decides before the tag.** A final tag with `WINDOWS_SIGNING=off` and no exception is refused by the guard. Before
   the pull request of step 1 is merged, the maintainers either set `signpath` or `kms` (the signing then has to be set up and
   tested) or review the exception for that one tag, which puts an "unsigned" banner on the release notes. This page does not choose.
   The state at the time of writing: `WINDOWS_SIGNING=off` without an exception. `v0.1.0`, `v0.2.0`, `v0.2.1`, `v0.3.0`, `v0.4.0` and `v0.4.1` were
   each released under an exception for exactly that tag, [ADR-0034](adr/0034-authenticode-signing-of-windows-release-artifacts.md)
   records them and [ADR-0048](adr/0048-release-scope-of-v0-3-0-to-v0-6-0.md) decided the one for `v0.3.0`.
   Without an exception, `off` is enough for release candidates only.
3. **Check the provenance before you tag.** The guard checks it for every commit since the previous release, and a refused
   final tag cannot be reused. So run `ci/check-commit-provenance.sh --range v<last>..<merge commit>` with a read-only token
   first, and record or fix what it names (`ci/provenance-exceptions.txt`).
4. Follow steps 2 to 12 of [Release a candidate](#release-a-candidate) with the tag `vX.Y.Z`. Step 6 is not needed any more, except for a package that no release has published before (v0.2.0: the two chart packages). If the
   repository on Artifact Hub carries its metadata already, step 10 is skipped for that chart: the next scan lists the new version by itself,
   and the workflow runs again only when the metadata file has to change.
5. A final tag can be used **once**. If a problem shows up after publication, fix it on `main`; the fix ships in the next release from `main` ([ADR-0054](adr/0054-fixes-ship-in-the-next-release-from-main.md)): `vX.Y.(Z+1)` while `main` holds no feature since `vX.Y.0`, otherwise `vX.(Y+1).0`, cut early for a security fix or a fix of data loss.

## Review the texts before every tag

A release archive is immutable. Some repository files are copied into it, and the text in them is read for as long as the release
exists, long after the sentence "no release has been published yet" stopped being true. Read the files below against the
"Unreleased" section of `CHANGELOG.md` and the changes since the last tag before you tag. `deploy/release/goreleaser.yaml`
(`archives`, `files`) is the authority; this list is its state at the time of writing:

| Archive | Repository files in it |
|---|---|
| `myriarchd_*` (the server image is built from the `myriarchd`, `myrctl` and `myriarch-sim` archives) | `README.md`, `LICENSE`, `THIRD_PARTY_NOTICES`, `deploy/helm/`, `deploy/compose/`, `deploy/docker/`, `examples/quickstart/` |
| `myrctl_*` | `README.md`, `CHANGELOG.md`, `LICENSE`, `THIRD_PARTY_NOTICES` |
| `myriarch-updater_*` | `deploy/scripts/` (the installer of the platform), `deploy/supervisor/`, `deploy/systemd/`, `deploy/updater/`, `deploy/windows/` (`README.md`; on Windows also `Set-ServiceEnvironment.ps1`), `LICENSE`, `THIRD_PARTY_NOTICES` |
| `myriarch-sim_*` | `examples/sim/`, `LICENSE`, `THIRD_PARTY_NOTICES` |

The notes of a candidate are rendered from the "Unreleased" section of `CHANGELOG.md` (`ci/release/notes.sh`), so that section is
read as part of the release as well.

1. **Compare, do not trust.** Read `README.md`, the pages of `docs/` and the website against the changelog and the commits since
   the last tag: commands, flags, defaults, version numbers, platforms, support levels and what is signed. A sentence that claims
   more than the release delivers (a signed Windows file, a signed macOS binary, an OCI chart) is wrong, whatever the plan says.
   A reader who did not write the change (a maintainer, or a review tool whose findings a maintainer reads) reads every page added
   or changed since the last tag (`git diff --name-status v<last>..HEAD -- README.md docs website deploy plugins`) against the code it
   describes: settings against `internal/config/config.go` and `docs/reference/configuration.md`, metrics against
   `docs/reference/metrics.md`, commands and flags against `docs/reference/cli/`, the procedures of the operations manual against
   the scripts that test them (`hack/kind/upgrade.sh` and the scenario `upgrade` of `scripts/host-e2e/linux.sh`), and the agent
   skill in `plugins/myriarch/` against the pages, commands and URLs it names. Only a finding that makes a text wrong blocks the
   tag; the rest goes to the next version.
   Read the pages as they are deployed on <https://myriarch.dev/> as well, not only their sources: the landing page, `/docs/` and
   `/project/what-is-myriarch/` are what a reader finds first, and a source that is right can still be deployed from an old build.
2. **Files in the archives describe the process.** Every sentence must be true when the archive is created and still true after
   publication, until the next version. Write "release candidates are published as GitHub pre-releases", not "no release has
   been published yet", "available from v0.1.0" or "will be published". Search the files of the table:

   ```bash
   grep -rniE "no release|not (yet )?published|first release|available from|planned for|will be (published|released)|/v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?/|--branch v[0-9]" \
     README.md CHANGELOG.md deploy examples
   ```

   Every hit is read, not only the ones that look wrong. Commands that fetch a file or a branch of a tag must not name a tag that
   does not exist yet: use a placeholder such as `v<version>`.
3. **Other texts may name the state, but only if the update after publication changes them.** `SECURITY.md`, `docs/` and the
   website are not in the archives. Prefer wording that needs no edit; where a page must name the state, it is on the list of
   [After every publication](#after-every-publication).
4. **Upgrade notes and support statements.** The upgrade page, the "Upgrade notes" of the changelog, the support levels and the list
   of tested platforms (`docs/operations/tested-platforms.md`) say the same, and what they say about migrations, settings and
   platforms is what the tests of this release cover. The notes of the release repeat the list of tested platforms.
5. **Run the gates for the texts:** `make docs-check` and `make website-check`.
6. **Stale promises.** `ci/check-versions.sh` fails when a text outside `docs/adr/`, `CHANGELOG.md` and `changelog.d/` says
   "planned for" or "until" a version up to `VERSION`, or when a placeholder page has `planned` up to `VERSION`. Write the page
   or change the sentence in the pull request that prepares the release. The gate knows only these two phrases (with or without
   "the", "release", "version" or "of" and Markdown or HTML around the version, but not "v0.2", "v0.2.x" or a range): step 1 still applies. It reports the file and the line; a false alarm is solved by rewording ("before v1.2.3
   ..." for the past), not by an exception list.
7. **The agent skill covers the release.** Every "Added" and "Changed" bullet of the "Unreleased" section that adds or changes
   a user-facing task, page or action has its place in `plugins/myriarch/skills/myriarch/` (`SKILL.md` or a guide in
   `references/`); a new UI page, tab or read call has its place too. `go test ./internal/skilldoc/` passes. A function that the
   previous minor release lacks is marked "Available from vX.Y.Z"; remove the marks that name an earlier release.
   Then do a dry run: an agent that has only the skill of the candidate does the tasks of the new "Added" and "Changed" bullets on a
   test installation of the candidate (for example `make dev` on the merge commit). Each step that it gets wrong is fixed in the skill
   or in the page before the tag.
8. **Interfaces.** Compare the interfaces between the previous tag and the candidate, for example
   `git diff v<previous>..HEAD -- api/openapi.yaml docs/reference/configuration.md docs/reference/gitops-schema.md docs/reference/environment-variables.md docs/reference/metrics.md deploy/helm/myriarch/values.schema.json deploy/helm/myriarch-collector/values.schema.json docs/reference/cli/`.
   Every removal or rename needs a "Deprecated" entry one minor release earlier (from beta on; in 0.x at least an entry under
   "Upgrade notes"), and every change a line in its section of the changelog
   ([rules](operations/tested-platforms.md#compatibility-and-deprecation)).

## After every publication

When `finalize` is green and the smoke jobs have been checked, open a pull request that updates the status. These files are not in
the archives, so they can follow the release:

1. **`website/data/release.yaml`**, the single source of the release status. After a candidate set `candidate: "vX.Y.Z-rc.N"` (and
   `final: ""` only while no final release exists; otherwise `final` keeps the last final release); after a final release set `final: "vX.Y.Z"` and `candidate: ""`. The status chip of the landing page
   (`website/layouts/_partials/landing/hero.html`) is derived from it, and `website/scripts/check-landing.py` fails when the
   chip and the file differ. So is the `version` in the structured data of the home page (`website/layouts/_partials/seo/`), which
   `website/scripts/check-seo.py` compares with the file. A candidate of a later version does not replace a final release in the chip. The release workflow
   never writes this file (it has no write access to the repository), and `README.md` and `docs/` cannot read it: they are plain
   Markdown, which is why they describe the process.
2. **The pages that say whether images exist, name a release or state what the release contains:** `docs/_index.md`,
   `docs/getting-started/_index.md`, `docs/getting-started/docker-compose.md`, `docs/getting-started/kubernetes-kind.md`,
   `docs/tasks/connect-a-host.md`, `docs/operations/install-helm.md`, `docs/operations/install-compose.md`, `docs/getting-started/first-host.md`, `docs/operations/install-collector-helm.md`,
   `docs/operations/tested-platforms.md`,
   `docs/security/verify-releases.md`, `website/data/landing.yaml`, `website/data/llms.yaml`,
   `website/content/project/faq.md`, `website/content/project/comparison.md` and
   `website/content/project/what-is-myriarch.md`. Check that every tag they name exists, that the commands that name a version
   use the new one, that their sentences about the images are true, and that the landing page and `llms.txt` name the core of the
   release. Then search the previous version and the wording that the release has ended, and read every hit (the ADRs are left out):

   ```bash
   PREV=0.1.0; NEW=0.2.0
   grep -rnE "planned for v?${NEW}|[Bb]efore v${NEW}|not part of v${PREV}|VERSION=${PREV}|--version ${PREV}|first release|v${NEW}-rc\." \
     docs deploy/helm website/content website/data ROADMAP.md SECURITY.md --exclude-dir=adr
   ```

3. **The deferred observations:** after the first candidate, write the results of the three observations of
   [First candidate](#first-candidate-what-to-observe) in this pull request, the one on re-run approvals also in
   `docs/security/model.md`, and remove the wording that defers them. The kind result is known from before the tag and the
   result of the `cosign.exe` directory from the log of `smoke-windows`; the re-run observation may need a throw-away
   candidate, so it can follow in a pull request of its own.

4. **The release post** if it is due now, see [Release post](#release-post), and the website pages that name the release.

5. **After a final release only: move the upgrade pins.** Set `UPGRADE_PREVIOUS_VERSION`, `UPGRADE_PREVIOUS_CHART` and
   `UPGRADE_PREVIOUS_SERVER_IMAGE` in `hack/kind/versions.env` to that release, with the digests from `crane digest`, as
   [Upgrade test](../hack/kind/README.md#upgrade-test) of `hack/kind/README.md` describes. This is the one rule for the starting point
   of the upgrade tests: the release pinned in `hack/kind/versions.env`, which is the newest final release (a patch release
   included). The host scenario `upgrade` reads the same pin. When the release added a migration, add the SHA-256 of its file to
   `releasedHashes` in `internal/store/migrations/upgrade_test.go`.

Texts in the archives (the files in the table of [Review the texts before every tag](#review-the-texts-before-every-tag), among
them `README.md`, `CHANGELOG.md` and the chart) are not touched here: they are right already, or the next release corrects them.
Other files of the repository, such as `deploy/README.md`, are not in an archive and can follow the release like the pages above.

## Artifact Hub

Artifact Hub lists each chart as a repository of its own: `myriarch` with the server chart (`oci://ghcr.io/myriarch/charts/myriarch`) and
`myriarch-collector` with the collector chart (`oci://ghcr.io/myriarch/charts/myriarch-collector`). Each shows "Verified publisher" when its
chart repository holds, under the tag `artifacthub.io`, a metadata file with its own repository ID. The file carries the repository ID, which exists only after the board has
added the repository on Artifact Hub, and that needs a published chart. So the upload is not a job of the release workflow: a workflow of its
own, `.github/workflows/artifacthub.yml`, does it after the release, started by hand. Do the steps in this order (once per chart):

1. **Publish the chart.** The release of a candidate or of a final version has finished (`finalize` is green), so the chart repository has a
   version tag. The workflow refuses to run without one (`chart_not_published`).
2. **Create the repository on Artifact Hub** (the board, once per chart). Sign in at <https://artifacthub.io>, accept the terms of use and open the
   control panel. Add a repository of the kind "Helm charts": for the server chart with the name `myriarch`, the display name `Myriarch` and the URL
   `oci://ghcr.io/myriarch/charts/myriarch`, for the collector chart with the name `myriarch-collector` and the URL
   `oci://ghcr.io/myriarch/charts/myriarch-collector`.
3. **Copy the repository ID** from the card of that repository in the control panel. It is a UUID in lower case. Each repository has its own ID.
4. **Run the workflow on the release tag.** On GitHub open Actions, "artifacthub", Run workflow, choose the release tag that was just published (`vX.Y.Z` or `vX.Y.Z-rc.N`; the input `chart` exists only in tags after `v0.2.1`)
   under "Use workflow from", choose the chart (`myriarch` or `myriarch-collector`) and enter the ID of that chart's repository. A branch, `main` included, and any other tag are refused: the environment `release` admits only
   tags `v*`, and the script checks the tag shape again. The workflow file has to be on `main` and in the tag; a fix to it takes effect with the
   next tag, because a tag is never moved. The job `tools` builds the pinned `crane`; the job `publish` waits for the approval in the
   environment `release` (three jobs use that environment: `sign-windows` and `finalize` of the release workflow and `publish` of this one) and
   shows the digest of the uploaded artifact in its job summary. The ID becomes part of a public file, so enter nothing else.
   The workflow writes the tag `artifacthub.io` of the chosen chart repository and nothing else, and it refuses an ID that the other chart
   repository already carries (`id_in_use`: the two repositories have different IDs, so the same ID in both is a mix-up). It can run again (it
   overwrites only that tag) and works the same whether the repository was added after a candidate or after the final version.
   The input `chart` exists only in the workflow of the tags after `v0.2.1`: the workflow runs from the tag and a tag is never moved, so the
   collector chart gets its metadata with the first run on the next tag (step 10 of that release, with `myriarch-collector`). The tags
   `v0.2.0` and `v0.2.1` keep the workflow with one input, which writes the server chart only.
5. **Check the result.** After the next scan of the repository, Artifact Hub shows "Verified publisher" on the card of that repository (the
   control panel shows the time of the last scan and its errors).

The file has exactly one key, `repositoryID`. It has no `owners`; an owners entry would put an e-mail address into a public file, and
the board has to ask for it explicitly, in a change of its own.

The page of a chart on Artifact Hub shows the `README.md` of the chart package. The READMEs are written for GitHub and the website, with links relative to the file (`../../../docs/operations/install-helm.md`), which do not resolve on artifacthub.io. `ci/release/chart-package.sh package` therefore rewrites every relative link in the copy of the README that it packages, for both charts: a link to a file becomes `https://github.com/myriarch/myriarch/blob/<tag>/<path>`, a link to a directory `https://github.com/myriarch/myriarch/tree/<tag>/<path>`, and an anchor is kept. Links with a scheme, links to a heading of the README itself (`#...`) and text in fenced code blocks, code spans and HTML comments stay as they are. The packaging stops with `chart_readme_link` when a link names a path that the tagged commit does not have (the script reads the tree of the commit with `git ls-tree`, so the sparse checkout of the job `chart` is enough), leaves the repository, starts with `/`, is a relative image or has a form that the script cannot rewrite; `chart-package.sh verify`, and with it the job `verify-chart`, refuses a package whose README still has a relative link. The READMEs in the repository keep their relative links. A published chart keeps the README it was published with: the listing of `0.2.0` keeps its relative links.

Artifact Hub lists every version tag of the repository, release candidates included. A repository that is added after a candidate
therefore shows the candidate until the final version is published. Artifact Hub documents the chart annotation
[`artifacthub.io/prerelease`](https://artifacthub.io/docs/topics/annotations/helm/) for marking a version as a pre-release. The
`chart` job writes `artifacthub.io/prerelease: "true"` into `Chart.yaml` of the package of a candidate (`X.Y.Z-rc.N`); the package of
a final version has no such annotation, and the charts in the repository carry none. `ci/release/chart-package.sh verify` refuses a
candidate without the annotation and a final version with it (`chart_prerelease`). After the scan of a candidate, check that the
listing shows it as a pre-release.

## Release post

The news section of the website (`website/content/project/news/`, described in the section "News" of `website/README.md`) comes with
the branch of the first post; it is not on `main` before. The post for a release is prepared
in advance on a branch of its own and is **not merged before the release exists**, because it names the version, the date and the
links of a published release. It carries open markers (`[[PLACEHOLDER: …]]`, `[[ONLY IF IN RELEASE: …]]`, `[[ONLY FOR RC: …]]`). Whether
the first post comes with a candidate or only with the final version is the maintainers' decision; the steps are the same, and for a
candidate the post says that it is a release candidate.

1. **Rebase the branch** on the current `origin/main`.
2. **Fill the markers.** Version, date, the link of the release and of the chart (`oci://ghcr.io/myriarch/charts/myriarch`). Keep a
   line marked "only if in release" if the release contains what it says (check it against the release notes) and delete it
   otherwise. The command in the section "News" of `website/README.md` lists every open marker and must print nothing. Then
   `make website-check` is green.
3. **Review and merge** on the day of the tag: a second pair of eyes reads the post against the release notes, and the pull request
   is merged once the release is published.

## rc numbering and re-runs

- **Every attempt that needs a code or content change is a new candidate** (`rc.N+1`), prepared by a pull request that bumps
  `VERSION`. A tag is never moved, deleted or reused.
- **"Re-run failed jobs"** is the answer to a transient failure (a runner, a network or a registry error, an outage of GitHub or
  Sigstore). It re-runs only the failed jobs and the jobs that depend on them. **A gate is passed once per run:** a `sign-windows`
  that already passed is not asked again, so the privileged jobs `sign-blobs`, `push-images` and `draft` run again without a new
  approval, by anyone with write access to Actions. Whether `finalize` asks again after an approved attempt is not documented
  by GitHub in a form we could confirm, and the first published candidate, `v0.1.0-rc.3`, did not re-run it
  (see [First candidate](#first-candidate-what-to-observe)).
  Stale drafts of the tag are deleted and replaced, a second push of the same digest changes nothing, duplicate signatures and
  attestations are harmless, and `finalize` resumes after a run in which it had already published.
- **The resume path of `finalize`** (an attempt above 1) accepts a release that is already published when its assets are exactly
  the verified files. It cannot tell a publication by `finalize` from one made by hand between two attempts, which is forbidden
  (see [Never](#never)). After a re-run, check in the log of the failed attempt that `finalize` itself got as far as the PATCH.
- **Every run leaves valid credentials for the tag**, also a failed or abandoned one and each "Re-run all jobs" attempt: the
  signature bundle of `checksums.txt`, the signatures and attestations of the images and the build provenance. Deleting a draft
  does not revoke them. Proof that a file was released is `gh release verify-asset <tag> <file>`, not a valid signature.
- **Artifacts expire after one day.** If gate 2 waits longer than that, or a job has to be repeated after that, use "Re-run all
  jobs": it builds a new draft and new signatures. The image digests stay the same, because the images are reproducible.

## When something fails

| Job | Cause | What to do |
|---|---|---|
| `guard` | A guard check or `workflow_ref_mismatch` | The message names the cause. Fix it in a pull request and tag the next candidate (for a final tag, which is never reused: the next patch version), or wait for `ci-ok` and re-run. |
| `signing-tools`, `build-tools`, `ui`, `build-windows`, `package`, `images` | A build, a gate (dependencies, licenses, notices) or an artifact check failed | Fix it in a pull request and tag the next candidate. |
| `sign-windows` | The signing provider failed (in mode `off`: only the copy of the files) | Re-run. A provider issue is handled in the provider's change. |
| `sign-blobs`, `push-images` | Sigstore or ghcr.io unavailable, a token problem | Re-run failed jobs. |
| `push-chart` | Sigstore or ghcr.io unavailable, a token problem | Re-run failed jobs. The charts are pushed by digest and have no tag yet, so pushing the same digest again changes nothing and no manual deletion is needed. |
| `draft` | `release_exists` or `draft_foreign` | A published release of the tag exists, or someone else made a draft of it: tag the next candidate (the next patch version for a final tag), or delete the foreign draft by hand and re-run. |
| `verify`, `verify-images`, `verify-chart`, `verify-windows` | A verification failed | **Do not approve gate 2.** Fix forward with the next candidate. |
| `finalize`, `ghcr_not_public` | A package is still private | Make all packages public (step 6 above), then "Re-run failed jobs". |
| `finalize`, `image_tag_conflict` | An immutable image tag points to another digest | Investigate. Never move an immutable tag. |
| `finalize`, `release_not_immutable` | The release is published but not immutable | The release stays mutable. Enable release immutability before the next tag, and announce nothing until it is fixed. |
| `finalize`, `tag_moved` | `refs/tags/<tag>` does not exist (any more) or does not resolve to the tagged commit | Nothing was published. The tag was moved, re-created or deleted, against the ruleset: investigate, do not approve again, tag the next candidate. |
| `finalize`, `draft_foreign`, `draft_ambiguous`, `release_not_draft` | The release is not the draft that the workflow made, the tag has a second release, or the draft was published by hand; every re-read of the release repeats these checks | Nothing was published by this job (after the PATCH: see `release_assets_changed`). Investigate who changed the release, do not approve again, tag the next candidate. |
| `finalize`, `release_assets_changed` | After the PATCH the release (now immutable) differs from the verified files | **Do not use this release and do not announce it.** It cannot be changed or deleted into shape; say in its notes that it is void and publish the next version. |
| `finalize`, `release_state`, `release_attestation`, `release_asset_attestation` | The release is published, but GitHub does not (yet) show it as published or attested | "Re-run failed jobs": `finalize` resumes because the attempt is above 1, tags nothing twice and repeats the checks. |
| `smoke-*` | A problem found after publication | The release is immutable: fix forward in the next version and describe the problem in the release notes, which stay editable. A `[download_failed]` whose message says "retry window of 120 s used up" is an outage of github.com, not a problem of the release: use "Re-run failed jobs". Two kinds of step have a policy of their own and can fail during a shorter outage: the installation of kind, kubectl and helm in `smoke-kind` (`ci/install-tools.sh` retries the download of kubectl for up to 120 s and a `go build` of kind or helm up to 4 times, 5, 10 and 20 s apart, each only after a transient network error; "retry window of 120 s used up" or a `go build` that failed four times with a network error is an outage of dl.k8s.io or of the Go module proxy), and the service checks of `ci/release/smoke.sh` (`docker pull` from ghcr.io, `crane`, `cosign` and `gh`: `SMOKE_RETRIES` attempts, 3 by default, 10 s apart). Re-run the job in this case too. |

**Abandoned candidates.** Delete the draft of a candidate that never went through gate 2 with
`gh release delete <tag> --repo myriarch/myriarch --yes`, **without** `--cleanup-tag`. Untagged image versions left by a failed
candidate may stay. Delete a package version only after you checked that no published release uses it, and never delete the
`sha256-<hex>` tags of a released digest: they hold the signatures and attestations that verification needs.

## Never

- Publish the draft by hand. `finalize` binds the publication to the verified files.
- Move, re-create or delete a tag, or delete a published release.
- Rename `.github/workflows/release.yml`, call it as a reusable workflow, or move signing into another workflow.
- Add `workflow_dispatch` or any other trigger to the release workflow.
- Delete `sha256-<hex>` tags or package versions of a released image.
- Change the settings of [Before the first release](#before-the-first-release) from a script or an agent.
