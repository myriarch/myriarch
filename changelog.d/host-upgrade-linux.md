<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Added

- **Host test `upgrade`.** The host end-to-end test installs a Linux host with the published bundle of the previous release against the server of the commit, upgrades it by running the install command again with the bundle of the commit, and checks that both agents stay the same, connected and in sync before it updates the collector through the new updater.
