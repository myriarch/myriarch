---
title: "User manual"
weight: 20
description: "The user manual: step-by-step guides for working with hosts, the GitOps repository, rollouts, collector versions and releases."
---

This is the user manual. It is for the people who work with a running Myriarch: they connect hosts, keep the GitOps repository
and roll out configurations and collector versions. Each page is a how-to guide that solves one job from start to finish.
Installing and running the server is in the [administrator manual](../operations/_index.md). The
[concepts](../concepts/_index.md) explain why the system behaves as it does, and the [reference](../reference/_index.md) lists
every option. To set up a first system, start with [Getting started](../getting-started/_index.md).

| Guide | What it covers |
|---|---|
| [Manage many collectors with OpAMP and Git](manage-many-collectors.md) | Set up the server, a GitOps repository, the hosts and the first rollout. |
| [Connect a host](connect-a-host.md) | Enroll a Linux or Windows host with one command from the server (dialog *Add host*), or with the installation scripts on the manual path. |
| [Validate a GitOps repository](validate-a-gitops-repository.md) | Check and render configuration with `myrctl`, locally and in CI. |
| [Roll out a configuration change](roll-out-a-config-change.md) | Waves, approval, failure handling and rollback for a blueprint change. |
| [Roll out a collector version](roll-out-a-collector-version.md) | Version updates with the updater, webhook, AWX or experimental `gitops-pr` executor, and the choice in the UI within the Git frame. |
| [Upgrade the Collector on many hosts](upgrade-collectors-on-many-hosts.md) | Set the target version in Git and roll it out with an executor, when the supervisor cannot. |
| [Track releases and send notifications](track-releases-and-notify.md) | Upstream release tracking, breaking changes and notification channels. |

To start your own GitOps repository, begin with the template described in
[gitops-template/README.md](../../gitops-template/README.md). Connect a host, Validate a GitOps repository and Upgrade the Collector on many hosts work on any installation, for example
[First host in 15 minutes](../getting-started/first-host.md). Roll out a configuration change and the examples in Roll out a collector
version and Track releases use the running system of [Local development](../getting-started/local-dev.md), as each page says.
The guides to simulate a fleet, to connect a real supervisor and to run two replicas locally are listed under
[Try and develop](../getting-started/_index.md#try-and-develop).
