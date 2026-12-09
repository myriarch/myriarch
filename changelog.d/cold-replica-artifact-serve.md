<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Upgrade notes

- Upgrade the servers before the hosts, and let every replica fetch the target versions (at start, then every 10 minutes) before a version rollout with updaters of v0.4.x: a fetch longer than `artifacts.coldServeWait` (50 s) answers them 503, which fails their target; *Retry failed* recovers it ([high availability](docs/operations/high-availability.md#artifacts-on-every-replica)).

### Fixed

- A replica that has not fetched an artifact yet no longer holds a download until its fetch ends: every replica fetches the target versions in the background, and a download waits at most `artifacts.coldServeWait`, then answers 503 with `Retry-After` ([artifact cache](docs/design/opamp-server.md#artifact-cache)).
