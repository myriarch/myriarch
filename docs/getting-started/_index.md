---
title: "Getting started"
weight: 10
description: "Start here: run Myriarch, an open-source OpAMP server for OpenTelemetry Collectors, in production on one host, try it with Docker Compose, or develop with it on kind or from source."
---

Two pages are the way in. To run Myriarch for real, start with [First host in 15 minutes](first-host.md): the production
Compose setup (TLS on the server, secrets as files), the GitOps template in your own repository and one Linux host in its
fleet. To only try it, [Docker Compose](docker-compose.md) starts the server, PostgreSQL and 200 simulated collectors from
the release images; you need Docker, `curl` and a POSIX shell. After that, the documentation has two manuals: the
[user manual](../tasks/_index.md) for the people who work with hosts, the GitOps repository and rollouts, and the
[administrator manual](../operations/_index.md) for the people who install and run the server. If you want to know first what
Myriarch is and when it fits, read [What is Myriarch?](../../website/content/project/what-is-myriarch.md) and the
[comparison](../../website/content/project/comparison.md).

| Page | What you get |
|---|---|
| [First host in 15 minutes](first-host.md) | For production: the production Compose setup (PostgreSQL, TLS on the server, secrets as files), the GitOps template in your own repository and one Linux host in its fleet. CI runs its commands. |
| [Docker Compose](docker-compose.md) | To try it: the server, PostgreSQL and 200 simulated collectors on one machine from the release images, in development mode; your own GitOps directory, reset. |

## Try and develop

These pages run the server in a laboratory setup or on a development machine. None of them is a production installation.

| Page | What you get |
|---|---|
| [Kubernetes on kind](kubernetes-kind.md) | A kind cluster with the server chart and the collector chart (a gateway and a node agent), the sign-in to the UI, a first configuration rollout and a first version rollout, in about ten minutes (measured in CI). |
| [Your first fleet and rollout](first-fleet-and-rollout.md) | A guided first session from source: write a fleet and a rollout policy, enroll ten simulated collectors with an enrollment token and roll out a change in two waves with an approval. |
| [Local development](local-dev.md) | From the source code to a running server with a sample fleet: build, start, sign in, change the GitOps repository, call the REST API, validate and render configuration with `myrctl`. |
| [Simulate a fleet](../tasks/simulate-a-fleet.md) | Thousands of simulated supervisors and updaters with `myriarch-sim`. |
| [Connect a real supervisor](../tasks/connect-a-real-supervisor.md) | The upstream OpAMP Supervisor and `otelcol-contrib` on your machine. |
| [Run two replicas locally](../tasks/run-two-replicas-locally.md) | Leader election and failover with two `myriarchd` replicas. |

The demo policies of the tutorials use a health wait of 30 seconds, so a rollout takes about a minute after you approve its
last wave. The kind probe in [hack/kind/README.md](../../hack/kind/README.md) builds the same kind of cluster from zero and
runs numbered checks against it. For the development guide see [development.md](../development.md).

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
