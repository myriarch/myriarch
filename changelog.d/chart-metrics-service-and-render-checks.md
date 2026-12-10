<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Upgrade notes

- Helm chart: with `config.server.trustedProxies` or `config.opamp.clientCertHeader` set and `networkPolicy.enabled` false, the render fails. Enable the NetworkPolicy
  or set `networkPolicy.allowTrustedProxiesWithoutPolicy` ([details](docs/operations/install-helm.md#make-the-server-reachable-for-agents)).
- Helm chart: a `LoadBalancer` or `NodePort` Service fails the render without `service.allowExternalType`; for a `LoadBalancer`, consider
  `service.loadBalancerSourceRanges` ([details](docs/operations/install-helm.md#upgrade-and-uninstall)).
- Helm chart: a `config.server.publicUrl` host that is not among the edge host names gives a warning in the notes, and fails the
  render from v0.6.0 ([details](docs/operations/install-helm.md#make-the-server-reachable-for-agents)).
- Helm chart: the metrics are served by the Service `<fullname>-metrics` (`myriarch-metrics` for the release `myriarch`); a scrape configuration that targets the main Service must
  target the metrics Service and set `job` to the full name of the chart with a relabeling, so that the alert rules match ([details](docs/operations/monitoring.md#scrape-and-alert-with-the-helm-chart)).

### Changed

- The Helm chart serves the metrics through a separate ClusterIP Service that the ServiceMonitor selects, and checks the exposure
  settings when it renders ([details](docs/operations/install-helm.md#make-the-server-reachable-for-agents)).

### Deprecated

- A `config.server.publicUrl` host that is not among the edge host names of the Helm chart; the render fails from v0.6.0
  ([details](docs/operations/install-helm.md#make-the-server-reachable-for-agents)).
