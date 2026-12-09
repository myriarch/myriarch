---
title: "Administrator manual"
weight: 25
description: "The administrator manual: install Myriarch with Docker Compose or Helm and run it: authentication, hardening, upgrades, backup, monitoring, HA, air-gapped use."
---

This is the administrator manual. It is for the people who install and run a Myriarch server: installation with Docker Compose
or Helm, authentication, hardening, network and firewall rules, upgrade, backup, monitoring, high availability, air-gapped use and
troubleshooting. They are written for a reader who already knows the [concepts](../concepts/_index.md). Working with hosts, the
GitOps repository and rollouts is in the [user manual](../tasks/_index.md); a first installation starts at
[First host in 15 minutes](../getting-started/first-host.md).

| Page | What it covers |
|---|---|
| [Install with Docker Compose](install-compose.md) | The server on one host with Compose: PostgreSQL, TLS on the server itself, a Git source, secrets as files, upgrade and backup. |
| [Install with Helm](install-helm.md) | The server on Kubernetes with the Helm chart, from the repository or as a signed OCI chart: image, database, first sign-in, GitOps repository, access for agents and enrollment tokens. |
| [Authentication](authentication.md) | How people sign in (OpenID Connect, the bootstrap admin) and how agents enroll, with recipes for common identity providers. |
| [High availability](high-availability.md) | The leader failover after a hard failure and the setting that bounds it, and how to size `shutdownTimeout` and `terminationGracePeriodSeconds`. |
| [Upgrade myriarch](upgrade.md) | What to check before a server upgrade, the rolling update, the installer bundles and the way back. |
| [Backup and restore](backup-restore.md) | What to back up, how to restore the database and what the server does afterwards. |
| [Monitoring](monitoring.md) | The metrics and health endpoints, the alert rules of the chart and what to watch. |
| [Air-gapped installation and artifact mirror](air-gapped.md) | Run the server without internet access: images, installer bundles, the mirror toolkit and the release tracker. |
| [Support levels and tested platforms](tested-platforms.md) | The support level of every component and the host and Kubernetes platforms that the automated tests run on. |
| [Install the collector with Helm](install-collector-helm.md) | Collectors on Kubernetes from the collector chart, with the unchanged upstream images. |
| [Hardening guide and production checklist](production-checklist.md) | Thirteen actions that harden a production installation, what the Compose setup and the Helm production profile already do, the settings that the server refuses or that you decide, and how to check a configuration without starting the server. |
| [Network flows and firewall rules](network-and-firewall.md) | Every connection of the server and the managed hosts with port and purpose, and the firewall rules, proxy and CA settings that follow from them. |
| [Troubleshooting](troubleshooting.md) | Symptoms, causes and fixes, and the endpoints that help. |

The [architecture](../architecture.md) describes the data model and its retention, the artifact cache and the metrics and
health endpoints of the server.

Related: the [security model](../security/model.md) explains the controls behind these settings, the
[Helm chart README](../../deploy/helm/myriarch/README.md) covers Kubernetes, and
[deploy/README.md](../../deploy/README.md) lists the deployment artifacts and the host installation.
