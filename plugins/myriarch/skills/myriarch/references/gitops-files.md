# GitOps files of Myriarch

Load this file before you write or change GitOps files. It shows only the minimal shape. Every kind, field, selector rule
and validation code is in https://myriarch.dev/docs/reference/gitops-schema/, and the starter repository is
`gitops-template/` of the release tag; copy the closest file from `gitops-template/config` and change it.

## Envelope and layout

Every object is a YAML document with `apiVersion: myriarch.dev/v1alpha1`, a `kind` (Fleet, Blueprint, RolloutPolicy,
Executor or Inventory), a `metadata.name` (a DNS label, unique per kind) and a `spec`. Unknown fields are errors.

```text
config/                  gitops.path of the server; every *.yaml and *.yml file below it is read as an object
  blueprints/  fleets/  policies/  executors/  inventory/
  samples/agents/        sample agents, not objects; every fleet is rendered for the samples that match it
ci/components-otelcol-contrib-<version>.json   component list, outside config/
```

Any other YAML file below `config/` makes the whole state invalid. A fleet without a matching sample passes
`myrctl validate --strict` but is never rendered, so add one sample per kind of host.

## Skeletons

Fleet (assigns agents to a blueprint, an update executor and policies). Without `spec.collector.version` the version is
not managed; set it to the version that your collectors run, in a merge request without any configuration change:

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
  blueprint: linux-host
  parameters:
    gatewayEndpoint: gateway.example.com:4317
  rollout:
    configPolicy: canary-then-all
```

Blueprint (the collector configuration with parameters; `[[ ... ]]` is the template syntax, and a value that starts with
`[[` goes in quotes):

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
    exporters:
      otlp_grpc/gateway:
        endpoint: "[[ .params.gatewayEndpoint ]]"
    service:
      pipelines:
        metrics:
          receivers: [otlp]
          exporters: [otlp_grpc/gateway]
```

Executor (a fleet names it with `spec.update.executor: awx` and `spec.update.executorRef: awx-linux`; the secret is only named, never stored in Git; see
`gitops-template/config/executors/awx-linux.yaml`):

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: Executor
metadata:
  name: awx-linux
spec:
  type: awx
  awx:
    url: https://awx.example.com
    jobTemplateId: 1
    tokenEnv: MYRIARCH_EXEC_AWX_TOKEN
```
