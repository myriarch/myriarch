<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Added

- Production setup for one host with Docker Compose: PostgreSQL, `myriarchd serve` with its own TLS, a Git source over HTTPS and secrets as files; see [Install with Docker Compose](docs/operations/install-compose.md).

### Removed

- `deploy/compose/docker-compose.yaml`, the development Compose file that built from source. Use `make dev` for development and `deploy/compose/quickstart.yaml` for an evaluation ([Run from source](docs/getting-started/local-dev.md)).
