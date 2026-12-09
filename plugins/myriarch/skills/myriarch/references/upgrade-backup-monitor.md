# Operate the server: upgrade, back up, monitor

Use when: "upgrade myriarch", "back up the database", "restore", "monitoring and alerts", "notifications to Teams, Slack or a
webhook", "the server is not ready", "two replicas", "no internet". Role: the user on the server or the cluster; `operator`
to test notifications.

## Ask before

An upgrade; a change of the server configuration or of chart values (monitoring, notification channels) and the restart;
stopping the server; a restore, and after it each pause and each token revocation (name the rollouts and the agents); a key
rotation; a test notification.

## Steps

1. **Upgrade.** Back up first and read the "Upgrade notes" and the "Deprecated" entries of every release in between. Upgrade
   from the previous minor release only, the server first, then the updaters: a server supports the updaters of its own and of
   the previous minor release (Available from v0.5.0,
   https://myriarch.dev/docs/operations/tested-platforms/#compatibility-and-deprecation). From v0.1.0 or v0.2.x go to v0.3.0
   first (https://myriarch.dev/docs/operations/upgrade/#from-v010). Helm:
   `helm upgrade myriarch oci://ghcr.io/myriarch/charts/myriarch --version <version> -n myriarch -f myriarch-values.yaml`,
   never `--reuse-values`. Compose: `export MYRIARCH_VERSION=<new version>`, then `docker compose pull && docker compose up -d`.
   With `database.migrateOnStart` off, `myriarchd migrate --check` exits 0 (ready), 3 (pending) or 4 (incompatible). Copy the
   host commands again once every replica runs the new version.
2. **Back up.** `pg_dump --format=custom`; for Compose use the `docker compose exec` variant. The backup holds secret
   material: store it encrypted. For Compose also keep `compose.yaml`, `myriarchd.yaml` and `secrets/` in an encrypted backup.
3. **Restore.** Stop the server: Kubernetes scales the Deployment to 0; Compose runs `docker compose stop myriarchd` (the
   service `postgres` keeps running). Restore into an empty database, never into one that a server has written to since the
   backup. Start the same or a newer version: scale back, or `docker compose start myriarchd`. Then open *Rollouts* at once,
   compare `GET /api/v1/rollouts?active=true` with what the hosts report and pause what does not match. Revoke again the
   tokens revoked since the backup.
4. **Monitor.** Metrics are on port 9090 without authentication. Aggregate the leader gauges with `max by`. Use `/healthz`
   and `/readyz`, the chart values `serviceMonitor.enabled` and `prometheusRule.enabled`, and the alerts.
5. **Notifications.** Channels exist only in the configuration (`notifications.channels[]`). Use `events: ["release.*"]`,
   because a release with breaking changes sends `release.breaking` and not `release.new`. *Settings* > *Notifications*
   (*Notification channels*) > *Send test*, or `GET /api/v1/notifications/channels` and
   `POST /api/v1/notifications/channels/<name>/actions/test`.
6. **More.** High availability, air-gapped operation, and the rotation of the keys that the database holds (hardening
   action 13).

## Verify

`/readyz`. `GET /api/v1/system/info`: the `version` of every entry of `replicas`. *Settings* > *System* > *Replicas*.

## Recover

Going back: `helm rollback` only while no migration raised the compatibility level; otherwise restore the backup with the
old version.

## Never

Delete the database volume (`pgdata`), a PVC or the database without a fresh backup. `docker compose down -v` deletes the
volumes `pgdata` and `myriarchd-data`. Never restore into a database that a server has written to since.

## Pages

- https://myriarch.dev/docs/operations/upgrade/#before-you-start
- https://myriarch.dev/docs/operations/upgrade/#server
- https://myriarch.dev/docs/operations/upgrade/#hosts
- https://myriarch.dev/docs/operations/upgrade/#going-back
- https://myriarch.dev/docs/operations/install-compose/#upgrade
- https://myriarch.dev/docs/operations/install-compose/#back-up
- https://myriarch.dev/docs/operations/backup-restore/#the-backup-contains-secret-material
- https://myriarch.dev/docs/operations/backup-restore/#restore
- https://myriarch.dev/docs/operations/backup-restore/#after-a-restore
- https://myriarch.dev/docs/operations/monitoring/#metrics
- https://myriarch.dev/docs/operations/monitoring/#health-endpoints
- https://myriarch.dev/docs/operations/monitoring/#alerts
- https://myriarch.dev/docs/operations/monitoring/#scrape-and-alert-with-the-helm-chart
- https://myriarch.dev/docs/tasks/track-releases-and-notify/#configure-notification-channels
- https://myriarch.dev/docs/tasks/track-releases-and-notify/#verify-webhook-deliveries
- https://myriarch.dev/docs/operations/high-availability/
- https://myriarch.dev/docs/operations/air-gapped/
- https://myriarch.dev/docs/operations/production-checklist/#13-rotate-the-keys-that-the-database-holds
