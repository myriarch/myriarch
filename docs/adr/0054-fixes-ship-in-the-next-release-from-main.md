# 0054. Fixes ship in the next release from main

- Status: Accepted
- Date: 2026-12-06
- Related: [ADR-0035](0035-release-workflow-with-keyless-signing-and-verification-before-publication.md), [ADR-0048](0048-release-scope-of-v0-3-0-to-v0-6-0.md)

## Context

[ADR-0035](0035-release-workflow-with-keyless-signing-and-verification-before-publication.md) point 6 says that "a defect in a final release is fixed in the next patch release", and the security policy promised patch releases of the latest minor. The release workflow builds a tag only from commits on `main` (`ci/release/guard.sh`). Once a feature has landed on `main` after a minor release, a patch release of that minor cannot be built, because it would carry the feature. The promise cannot be kept without a release branch, and a single maintainer cannot keep one up.

## Decision

We will not keep release branches. A fix reaches users in the next release from `main`: a patch release while `main` holds no feature since the last minor release, otherwise the next minor release. A security fix or a fix of data loss cuts that minor release early.

This supersedes the clause "a defect in a final release is fixed in the next patch release" in point 6 of ADR-0035. The rest of point 6 and of ADR-0035 stays. [SECURITY.md](../../SECURITY.md#supported-versions) states the rule for users and promises nothing more.

## Consequences

### Positive

- The promise matches what the release workflow can build, and the policy needs no second line of development.
- A fix is released from the same tested code that users get anyway.

### Negative

- A user who wants a fix must also take the features that landed since the last minor release.
- Early minor releases can come with little notice; the upgrade notes of each release remain the only guide.

## Alternatives considered

- **Release branches for the latest minor**: not chosen. They need a maintainer to backport and test, and the tag guard would have to accept commits that are not on `main`.
- **Keep the promise of patch releases and stop feature work after each minor**: not chosen. It would hold development for the time a fix needs.
