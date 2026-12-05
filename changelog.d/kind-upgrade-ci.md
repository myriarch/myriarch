<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Added

- **The upgrade test on kind runs in CI.** The job `upgrade` of the workflow `e2e-kind` runs `hack/kind/upgrade.sh --fresh` (previous minor release to the commit, with the data compared) on pull requests that touch the probe or the chart, every night and on demand.
