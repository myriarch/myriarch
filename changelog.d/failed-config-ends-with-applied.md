<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Fixed

- An agent no longer stays `failed` after its collector crashed while the supervisor applied the configuration, as in a version update that was rolled back: an `APPLIED` for the same configuration ends the failed marker ([server behaviour](docs/design/opamp-server.md#applied-ends-the-failed-marker)).
