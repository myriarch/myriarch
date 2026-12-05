<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Changed

- GitOps sync errors name the next step (`reason` of `sync_failed`, new issue code `path_not_found`), and a manual sync answers 412 while `gitops.enabled` is `false`. The webhook syncs only for push events of the configured repository and branch (JSON or GitHub's form encoding); other deliveries get 202 without a sync, so copy the new `notify-myriarchd` job of the GitOps template. [Details](docs/operations/troubleshooting.md#gitops-fetch-errors)
