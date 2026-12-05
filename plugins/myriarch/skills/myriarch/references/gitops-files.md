# GitOps files of Myriarch

Load this file before you write or change GitOps files. Every field is listed at
https://myriarch.dev/docs/reference/gitops-schema/, and the starter repository is `gitops-template/` of the release tag.

Contents: envelope and layout, skeletons, selectors, blueprint rules, change the collector version.

## Envelope and layout

Every object is a YAML document with `apiVersion: myriarch.dev/v1alpha1`, a `kind` (Fleet, Blueprint, RolloutPolicy,
Executor or Inventory), a `metadata.name` (a DNS label, unique per kind) and a `spec`. Unknown fields are errors.

```text
config/                  gitops.path of the server; every *.yaml file below it is read as an object
  blueprints/  fleets/  policies/  executors/  inventory/
  samples/agents/        sample agents, not objects: myrctl and the server's validation render the fleets they match, so an error here makes the server reject the revision
ci/components-<version>.json   component list, outside config/
```

Any other YAML file below `config/` makes the whole state invalid.

## Skeletons

Start from the closest file in `gitops-template/config`. Together with `policies/version-canary-then-all.yaml` of the template,
which the Fleet names as its `versionPolicy`, these skeletons pass `myrctl validate --strict`.

Fleet (assigns agents to a blueprint, a collector version, an update executor and policies; replace `0.0.0` with the
version that your collectors run):

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: Fleet
metadata:
  name: linux-hosts
spec:
  priority: 100
  selector:
    matchAttributes:
      os.type: linux
    matchExpressions:
      - key: site.type
        operator: In
        values: [datacenter, office]
  blueprint: linux-host
  parameters:
    gatewayEndpoint: gateway.example.com:4317
  collector:
    distribution: otelcol-contrib
    version: 0.0.0
  update:
    executor: updater
  rollout:
    configPolicy: canary-then-all
    versionPolicy: version-canary-then-all
```

Blueprint (the collector configuration with parameters; `[[ ... ]]` is the template syntax):

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: Blueprint
metadata:
  name: linux-host
spec:
  parameters:
    - name: gatewayEndpoint
      type: string
      required: true
  config:
    receivers:
      otlp:
        protocols:
          grpc:
            endpoint: localhost:4317
    processors:
      batch:
        timeout: 5s
    exporters:
      otlp_grpc/gateway:
        endpoint: "[[ .params.gatewayEndpoint ]]"
    service:
      pipelines:
        metrics:
          receivers: [otlp]
          processors: [batch]
          exporters: [otlp_grpc/gateway]
```

`spec.extends: <blueprint>` builds on another blueprint (the template uses `base`), and `spec.fragments` add
configuration under a `when` expression.

RolloutPolicy (waves, approval and what happens on failure; a second policy for versions has the same shape with longer
deadlines and `onFailure: pause`, see `policies/version-canary-then-all.yaml`):

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: RolloutPolicy
metadata:
  name: canary-then-all
spec:
  waves:
    - name: canary
      selector:
        matchAttributes:
          labels.wave: canary
    - name: rest
      percent: 100
      requireApproval: true
  maxConcurrent: 5
  healthWait: 2m
  failureThreshold:
    maxFailed: 1
  onFailure: rollback
```

Inventory (puts hosts into waves; `match` takes exact attribute values, `labels` are server labels):

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: Inventory
metadata:
  name: waves
spec:
  entries:
    - match:
        site.id: site-001
      labels:
        wave: canary
```

Sample agent (`samples/agents/linux-01.yaml`, not an object; myrctl and the server's validation render the matching fleet for it): one per kind of host, with the attributes that the
supervisor and installer report (the template has more, such as `site.*` and `host.arch`) and the labels that the
enrollment token would set. Every fleet needs a matching sample and every sample must match a fleet
(`sample_unassigned`).

```yaml
name: linux-01
attributes:
  os.type: linux
  host.name: linux-01.example.com
  site.type: datacenter
  site.id: site-001
labels: {}
```

## Selectors

- `matchAttributes` is exact equality for every key; `matchExpressions` has the operators `In`, `NotIn`, `Exists`,
  `DoesNotExist` and `Glob` (`values` are required for `In`, `NotIn` and `Glob` and must be empty for the other two). All
  conditions must hold.
- Server labels from the enrollment token or the inventory are written `labels.<key>`. A host cannot set them. The
  attributes that a host reports (`os.type`, `site.*`) are fine for coarse selection, not for a security decision.
- Inventory `match` accepts exact attribute values only, not `labels.*`. Quote number-like values: `site.id: "0001"`.
- When selectors of fleets overlap, the highest `priority` wins. Equal highest priorities leave the agent unassigned
  (`fleet_ambiguous`), so give every new fleet its own priority.

## Blueprint rules

- Never put a list or a map inside a longer string. `"http://[[ .params.hosts ]]/x"` is a `template_error`. Write the whole
  value as one expression (`"[[ .params.hosts ]]"` stays a list) or convert it: `[[ join "," .params.hosts ]]`,
  `[[ toJson .params.hosts ]]`, `[[ str .params.hosts ]]`.
- A value that starts with `[[` goes in quotes, otherwise YAML reads a list (`unquoted_template`).
- A list is replaced as a whole when layers merge, not extended. Whoever changes `service.pipelines.*.receivers` writes
  the complete list.
- Every component must be in the component list and used in a pipeline or extension list (`unknown_component`,
  `unused_component`). Run `myrctl validate --strict`, which makes warnings errors.
- No secrets in Git. Collector secrets are `${env:NAME}` or `${file:/path}`, which the collector resolves on the host.
  Executor secrets are named only, for example `tokenEnv: MYRIARCH_EXEC_AWX_TOKEN`.

## Change the collector version

The component list belongs to one collector version. To move a fleet to a new version:

1. Take the list of the new version from an agent (`GET /api/v1/agents/<id>/components`) or from the release of the project
   (`examples/sim/components-otelcol-contrib-<version>.json`).
2. Replace the list in `ci/` and the variable `COMPONENTS` of the CI job that validates.
3. Only then set `spec.collector.version` of the fleets, in a merge request without any configuration change.
