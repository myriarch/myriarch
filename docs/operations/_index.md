---
title: "Operations"
weight: 50
description: "Run myriarchd in production: installation, authentication, upgrades, backup and restore, monitoring, security settings and troubleshooting."
---

These pages are for the people who run a Myriarch installation. They are written for a reader who already knows the
[concepts](../concepts/_index.md) and wants to operate the system reliably.

| Page | What it covers |
|---|---|
| [Install with Docker Compose](install-compose.md) | The server on one host with Compose: PostgreSQL, TLS on the server itself, a Git source, secrets as files, upgrade and backup. |
| [Install with Helm](install-helm.md) | The server on Kubernetes with the Helm chart, from the repository or as a signed OCI chart: image, database, first sign-in, GitOps repository, access for agents and enrollment tokens. |
| [Authentication](authentication.md) | How people sign in (OpenID Connect, the bootstrap admin) and how agents enroll, with recipes for common identity providers. |
| [High availability](high-availability.md) | The leader failover after a hard failure and the setting that bounds it, and how to size `shutdownTimeout` and `terminationGracePeriodSeconds`. |
| [Upgrade from v0.1.0 to v0.2.0](upgrade-to-v0-2-0.md) | Migrations and the rolling update, new and changed settings, the Helm chart, the installers and the deprecated Kubernetes collector files. |
| [Upgrade myriarch](upgrade.md) | What to check before a server upgrade, the rolling update, the installer bundles and the way back. |
| [Backup and restore](backup-restore.md) | What to back up, how to restore the database and what the server does afterwards. |
| [Monitoring](monitoring.md) | The metrics and health endpoints, the alert rules of the chart and what to watch. |
| [Air-gapped installation and artifact mirror](air-gapped.md) | Run the server without internet access: images, installer bundles, the mirror toolkit and the release tracker. |
| [Support levels and tested platforms](tested-platforms.md) | The support level of every component and the host and Kubernetes platforms that the automated tests run on. |
| [Install the collector with Helm](install-collector-helm.md) | Collectors on Kubernetes from the collector chart, with the unchanged upstream images. |
| [Hardening guide and production checklist](production-checklist.md) | Thirteen actions that harden a production installation, what the Compose setup and the Helm production profile already do, the settings that the server refuses or that you decide, and how to check a configuration without starting the server. |
| [Troubleshooting](troubleshooting.md) | Symptoms, causes and fixes, and the endpoints that help. |

The [architecture](../architecture.md) describes the data model and its retention, the artifact cache and the metrics and
health endpoints of the server.

Related: the [security model](../security/model.md) explains the controls behind these settings, the
[Helm chart README](../../deploy/helm/myriarch/README.md) covers Kubernetes, and
[deploy/README.md](../../deploy/README.md) lists the deployment artifacts and the host installation.
