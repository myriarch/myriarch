<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Upgrade notes

- `install-linux.sh` installs collector 0.166.0 when `--collector-version` is not given (before: 0.162.0); `--collector-version` and `-CollectorVersion` (still required on Windows) install any other version, and the frame in Git decides what a fleet runs ([Connect a host](docs/tasks/connect-a-host.md)).
- The collector chart's default images are collector and supervisor 0.166.0 ([chart](deploy/helm/myriarch-collector/README.md)).

### Changed

- Myriarch is built and tested against collector and supervisor 0.166.0; the update tests run from 0.165.0 to 0.166.0 ([upstream notes](docs/design/upstream-notes.md#upstream-status-as-of-2026-12-09)).
- The built-in table of deprecated component names has 69 entries instead of 56, for example `sqlserver`, `basicauth` and `spanmetrics` ([upstream notes](docs/design/upstream-notes.md#upstream-status-as-of-2026-12-09)).
