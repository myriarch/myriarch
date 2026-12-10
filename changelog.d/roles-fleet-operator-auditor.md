<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Upgrade notes

- Assign the roles `auditor` and `fleet_operator`, and add `auth.oidc.roleMapping.auditor` and `.fleetOperator`, only after every replica runs v0.5.0: an older replica gives an unknown role no permissions and refuses the new keys ([authentication](docs/operations/authentication.md#3-oidc-reference)).

### Added

- Two built-in roles between `viewer` and `operator`: `auditor` reads the audit log; `fleet_operator` chooses versions, operates rollouts, restarts agents and acknowledges releases ([roles](docs/security/model.md#roles)).
