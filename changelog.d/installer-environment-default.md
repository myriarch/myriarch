<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Fixed

- A host installed with the installer defaults got no configuration from the GitOps template and the quickstart, because the default environment `prod` is not in their `environment` enum.

### Upgrade notes

- The installers now set `deployment.environment.name` to `production` when `--environment` (`-Environment`) is missing. Pass `--environment prod` (`-Environment prod`) to keep the old value.
