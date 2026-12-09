---
title: "Documentation"
weight: 1
description: "Documentation of Myriarch, an open-source OpAMP fleet manager for OpenTelemetry Collectors: getting started, user and administrator manual, concepts, reference."
---

Myriarch manages fleets of OpenTelemetry Collectors over OpAMP. Git holds the declared state, the web UI and the REST API
operate within it, and every state-changing action is audited. The documentation has two manuals, one for the people who work
with the fleet and one for the people who run the server, and the concepts and the reference that both use. To decide first
whether myriarch fits, read [What is Myriarch?](../website/content/project/what-is-myriarch.md) for the facts in one place, the
[comparison](../website/content/project/comparison.md) of the OpAMP server options and the
[FAQ](../website/content/project/faq.md).

## Getting started

[Getting started](getting-started/_index.md) is the way in. To run Myriarch for real, follow
[First host in 15 minutes](getting-started/first-host.md): the production Compose setup, your own GitOps repository and one
host in its fleet. To try it first, [Docker Compose](getting-started/docker-compose.md) starts the whole system from the release
images in one command; it is a development setup. The pages under "Try and develop" run the system on kind or from source:
[Kubernetes on kind](getting-started/kubernetes-kind.md), [Local development](getting-started/local-dev.md) and
[Your first fleet and rollout](getting-started/first-fleet-and-rollout.md), which writes a fleet and a rollout policy and rolls
out a change in waves. The kind probe is described in [hack/kind/README.md](../hack/kind/README.md).

## User manual

The [user manual](tasks/_index.md) is for the people who work with the fleet, one job per page, for example
[manage many collectors with OpAMP and Git](tasks/manage-many-collectors.md), [connect a host](tasks/connect-a-host.md),
[validate a GitOps repository](tasks/validate-a-gitops-repository.md),
[roll out a configuration change](tasks/roll-out-a-config-change.md),
[roll out a collector version](tasks/roll-out-a-collector-version.md),
[upgrade the collector on many hosts](tasks/upgrade-collectors-on-many-hosts.md) and
[track releases and notify](tasks/track-releases-and-notify.md). To start your own GitOps repository, begin with the template
described in [gitops-template/README.md](../gitops-template/README.md). The guides to
[simulate a fleet](tasks/simulate-a-fleet.md), [connect a real supervisor](tasks/connect-a-real-supervisor.md) and
[run two replicas locally](tasks/run-two-replicas-locally.md) are for trying and developing.

## Administrator manual

The [administrator manual](operations/_index.md) is for the people who install and run the server:
[Install with Docker Compose](operations/install-compose.md), [Install with Helm](operations/install-helm.md) and
[Install the collector with Helm](operations/install-collector-helm.md), [authentication](operations/authentication.md)
(single sign-on, the bootstrap administrator, API tokens), the [hardening guide and production
checklist](operations/production-checklist.md), the [network flows and firewall rules](operations/network-and-firewall.md),
[troubleshooting](operations/troubleshooting.md), [High availability](operations/high-availability.md) and [Support levels and tested platforms](operations/tested-platforms.md).
For day-two work it has [Upgrade myriarch](operations/upgrade.md) (the notes of a release are in its entry of the
[changelog](../CHANGELOG.md)), [Backup and restore](operations/backup-restore.md), [Monitoring](operations/monitoring.md) and
[Air-gapped installation](operations/air-gapped.md).

## Concepts: understand how it works

[Concepts](concepts/_index.md) explains how the system works: [OpAMP, the Supervisor and the Collector](concepts/opamp.md), [GitOps](concepts/gitops.md) as the source of truth,
[agents](concepts/agents.md) and their identity, [blueprints](concepts/blueprints.md) and how they are rendered,
[fleets](concepts/fleets.md) and the target version, the [inventory](concepts/inventory.md), [rollouts](concepts/rollouts.md)
in waves and the [executors](concepts/executors.md) that apply version updates. The [architecture](architecture.md) describes
the components, the data flows and the rollout engine, and the [security model](security/model.md) the controls.

## Reference: look something up

[Reference](reference/_index.md) holds the exact definitions: the [GitOps schema](reference/gitops-schema.md) with every kind,
field, template function and issue code, the generated [command-line reference](reference/cli/_index.md), the generated
references for the [server configuration](reference/configuration.md), the
[environment variables](reference/environment-variables.md) and the [metrics](reference/metrics.md), the REST contract in
[api/openapi.yaml](../api/openapi.yaml), and the values of the [server chart](../deploy/helm/myriarch/README.md) and of the
[collector chart](../deploy/helm/myriarch-collector/README.md). The design
contracts in [design/](design/README.md) pin down protocols and behavior that code and tests follow.

## Security

The [security section](security/_index.md) describes the controls of the system: trust boundaries, agent and user
authentication, artifact verification, outbound connections and network policy. To report a vulnerability, read
[SECURITY.md](../SECURITY.md).

## Project: why and how it is built

The [decision records](adr/README.md) explain why the system is built the way it is. The [development guide](development.md)
covers the toolchain, the gates, the web UI and the end-to-end tests, and [releasing](releasing.md) describes the versioning
and the checks that a release tag must pass. The [roadmap](../ROADMAP.md) lists what is planned, and
the community files are [CONTRIBUTING.md](../CONTRIBUTING.md), [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md),
[GOVERNANCE.md](../GOVERNANCE.md), [MAINTAINERS.md](../MAINTAINERS.md) and [CHANGELOG.md](../CHANGELOG.md).

## License

The documentation is licensed under CC-BY-4.0 ([license text](../LICENSES/CC-BY-4.0.txt)), and code snippets inside it are
licensed under Apache-2.0 ([LICENSE](../LICENSE)). The same holds for the other Markdown files of the repository, apart from
the exceptions named in the [README](../README.md#license). See [ADR-0018](adr/0018-license-and-copyright.md) and
[ADR-0030](adr/0030-reuse-compliance-and-third-party-notices.md).
