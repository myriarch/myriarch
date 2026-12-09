<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Fixed

- Corrected statements of the Helm guide and the chart: PostgreSQL 15 or newer (not 14), a role that owns the database, 96 free connections
  for two replicas (not 60), poolers and TLS ([details](docs/operations/install-helm.md#prepare-the-database)); the chart sets no CPU limit.
