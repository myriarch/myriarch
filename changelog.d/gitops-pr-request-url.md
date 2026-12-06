<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Security

- **The `gitops-pr` executor keeps the link of a request only with the scheme of the API URL.** The host check accepts the API host and the web host, and treats an explicit default port like no port ([security model](docs/security/model.md)).
- **The website no longer ships KaTeX 0.16.47.** Mermaid 12.2.0 bundles a fixed KaTeX (advisory GHSA-238p-pmpm-9mq7); the website is not part of the release artifacts ([details](website/README.md#node-dependency-overrides)).
