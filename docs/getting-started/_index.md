---
title: "Getting started"
weight: 10
description: "Tutorials: run myriarch, an open-source OpAMP server for OpenTelemetry Collectors, on your own machine from source, with Docker Compose or on kind."
---

These pages are the tutorials of the documentation. They teach by doing: you follow the steps in order and end with a
working system. For a real installation, start with [First host in 15 minutes](first-host.md): the production Compose setup, your own
GitOps repository and one host in its fleet. To try Myriarch first, three paths lead to a working system. With Docker Compose, one file starts the server, PostgreSQL and the simulator from the
release images; you need only Docker. On Kubernetes, one script starts a kind cluster with the Helm charts of the server and of
the collector. From source, Myriarch runs on a development machine without a container runtime and without external services:
`myriarchd dev` starts the server with an embedded PostgreSQL, the example GitOps repository and well-known development logins,
and `myriarch-sim` connects simulated collectors to it.

| Page | What you get |
|---|---|
| [First host in 15 minutes](first-host.md) | The production Compose setup (PostgreSQL, TLS on the server, secrets as files), the GitOps template in your own repository and one Linux host in its fleet. CI runs its commands. |
| [Docker Compose](docker-compose.md) | The server, PostgreSQL and 200 simulated collectors on one machine from the release images, for an evaluation; your own GitOps directory, reset. |
| [Kubernetes on kind](kubernetes-kind.md) | A kind cluster with the server chart and the collector chart (a gateway and a node agent), the sign-in to the UI, a first configuration rollout and a first version rollout, in about ten minutes (measured in CI). |
| [Local development](local-dev.md) | From the source code to a running server with a sample fleet: build, start, sign in, change the GitOps repository, call the REST API, validate and render configuration with `myrctl`. |
| [Your first fleet and rollout](first-fleet-and-rollout.md) | A guided first session from source: write a fleet and a rollout policy, enroll ten simulated collectors with an enrollment token and roll out a change in two waves with an approval. |

If you want to know first what myriarch is and when it fits, read [What is Myriarch?](../../website/content/project/what-is-myriarch.md) and the [comparison](../../website/content/project/comparison.md). [Manage many OpenTelemetry Collectors with OpAMP and Git](../tasks/manage-many-collectors.md) leads from the tutorials to a fleet of real hosts.

The pages in [How-to guides](../tasks/_index.md) build on this setup. Start with [Simulate a fleet](../tasks/simulate-a-fleet.md)
to fill the system with agents, then roll out a [configuration change](../tasks/roll-out-a-config-change.md) or a
[collector version](../tasks/roll-out-a-collector-version.md).

To try the whole system on Kubernetes, with the Helm charts, real server pods and real collectors, follow
[Kubernetes on kind](kubernetes-kind.md). The kind probe in [hack/kind/README.md](../../hack/kind/README.md) builds the same kind
of cluster from zero and runs numbered checks against it. All three tutorials use demo policies with a health wait of 30
seconds, so a rollout takes about a minute after you approve its last wave; the pages say so. For a real installation read
[Install with Helm](../operations/install-helm.md), [Install the collector with Helm](../operations/install-collector-helm.md)
and the [production checklist](../operations/production-checklist.md).

## With an AI coding agent

The agent skill `myriarch` leads you from a first trial to day-2 operations: a production installation, a GitOps repository,
hosts, collector version updates, rollouts, finding and inspecting hosts, server upgrades and backups, and troubleshooting. It
follows the pages of <https://myriarch.dev>. It is for users of Myriarch, not for contributors. Install it
with npx:

```bash
npx skills add myriarch/myriarch
```

or in Claude Code:

```bash
claude plugin marketplace add myriarch/myriarch
claude plugin install myriarch@myriarch
```

Inside Claude Code you can also type `/plugin marketplace add myriarch/myriarch` and `/plugin install myriarch@myriarch`. Start
it with `/myriarch:myriarch` (installed as a plugin) or `/myriarch` (installed with npx); it also loads by itself when your
request matches. To update, run `claude plugin update myriarch@myriarch` (third-party marketplaces do not update by themselves
by default) or `npx skills update`.

The skill asks before every change, such as a command that starts or deletes containers, clusters or installers, a version
choice, a rollout action, a restart or a token; it never asks for a secret in the chat, and it keeps development mode on the
local machine. `npx skills` is a third-party tool that collects anonymous telemetry unless you set
`DISABLE_TELEMETRY=1`.
