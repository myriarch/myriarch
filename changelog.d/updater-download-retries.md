<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Added

- `myriarch-updater` has the setting `update.downloadHeaderTimeout` (default 60 seconds): how long a download waits for the answer of the server, bounded by `update.downloadIdleTimeout` too ([updater protocol](docs/design/updater-protocol.md#host-side-install-behaviour)).

### Fixed

- A version update no longer fails at once when the server or the mirror refuses a connection, times out or answers 429, 502, 503 or 504: the updater retries for a few minutes, and tries a download that was cut again after one minute instead of ten ([troubleshooting](docs/operations/troubleshooting.md#rollouts)).
