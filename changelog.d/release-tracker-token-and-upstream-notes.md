<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Documentation

- The optional GitHub token of the release tracker (`releases.tokenFile`; in Helm also the Secret key `github-token`) is documented for Compose, Helm and troubleshooting: a shared address can exhaust GitHub's 60 requests an hour and cause `unknown_version` ([details](docs/operations/troubleshooting.md#server-and-gitops)).
- Upstream notes for 0.163.x to 0.166.0 (the end-to-end test passes with 0.166.0): 0.163.0 has no `otelcol-contrib` archives (use 0.163.1), and from supervisor 0.166.0 a restart during an apply reports `FAILED` ([details](docs/design/upstream-notes.md#restart-while-a-remote-config-is-applying)).
