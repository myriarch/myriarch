<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Removed

- `deploy/examples/production/` is gone. Use `deploy/helm/myriarch/examples/production.yaml` (Helm) or `deploy/compose/production/` (Compose); the alert rules come from the chart ([Monitoring](docs/operations/monitoring.md)); the gateway overlay moved to `contrib/legacy-kubernetes-collector/production-overlay/`.
