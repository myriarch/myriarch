<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Deprecated

- `apiVersion: myriarch.dev/v1alpha1` is renamed to `myriarch.dev/v1beta1` in v0.6.0 without field changes; `v1alpha1` stays accepted for at least two minor releases ([rules](docs/operations/tested-platforms.md#compatibility-and-deprecation)).
- The manifests in `contrib/legacy-kubernetes-collector`, deprecated since v0.2.0, are removed in v0.6.0; use the collector chart ([Install collectors with Helm](docs/operations/install-collector-helm.md)).
