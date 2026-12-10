<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Upgrade notes

- During the rolling update to this version, a replica of v0.4.x that receives the report (or that is the leader running the rollouts) of a supervisor restart during an apply still marks the configuration failed; *Retry failed* offers it again ([troubleshooting](docs/operations/troubleshooting.md#rollouts)).

### Fixed

- A supervisor of 0.166.0 or newer that restarts while it applies a configuration no longer fails the rollout target: the server offers the configuration once more per agent and configuration, and a second such restart marks it failed ([server behaviour](docs/design/opamp-server.md#supervisor-restart-during-an-apply)).
