<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Fixed

- Windows hosts could fail a version update at installing, and a retry of the failed target could fail again, when another process, such as an antivirus scan, briefly held the new collector binary; the updater now retries
  ([details](docs/design/updater-protocol.md#host-side-install-behaviour)).
