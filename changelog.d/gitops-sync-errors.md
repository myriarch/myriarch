<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Changed

- Failed GitOps fetches with a known cause carry a `reason` (issue `sync_failed`), a missing `gitops.path` gets the new issue code `path_not_found`, and the GitOps page names the next step for both; other errors show their code and message. [Details](docs/operations/troubleshooting.md#gitops-fetch-errors)
