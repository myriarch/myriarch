---
title: "Monitoring"
weight: 100
description: "Monitor the myriarch server with its metrics, health endpoints and alerts."
---

This page covers what to scrape, what to alert on and what the server writes to its log. The metrics themselves are listed in
the [metrics reference](../reference/metrics.md), which is generated from the code; this page does not repeat them.

## Metrics

`myriarchd` serves `/metrics` on its own listener, `server.metricsListenAddr` (default `:9090`). An empty value serves
`/metrics` on the main listener `server.listenAddr` instead. Setting `telemetry.metrics` (default `true`) to `false` switches the endpoint off.

The endpoint has no authentication. Keep the port away from everybody except Prometheus. The Helm chart does this with a
NetworkPolicy: port 9090 is reachable only from `networkPolicy.metrics.from`, and an empty list means nobody, so set it to the
namespace of your Prometheus:

```yaml
networkPolicy:
  metrics:
    from:
      - namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: monitoring}}
```

Outside Kubernetes, bind the listener to an internal address or restrict the port in a firewall.

The gauges `myriarch_agents` and `myriarch_config_sync` are computed by the leader replica only. Aggregate them with `max()` over the replicas and keep their labels, for example `max by (status, kind) (myriarch_agents)`, or `sum by (status) (max by (status, kind) (myriarch_agents))` for the agents of all kinds. Every replica reports
`myriarch_leader` (1 on the leader, 0 on the others): `max(myriarch_leader)` tells whether a leader exists, and
`sum(myriarch_leader)` counts the leaders, as the two leader alerts do.

## Health endpoints

| Endpoint | Meaning |
|---|---|
| `GET /healthz` | The process runs. Answers `ok`. The metrics listener serves it too. |
| `GET /readyz` | Ready (`ready`, 200) or not (`not ready`, 503). Ready means that the database answers, the schema fits the binary and the event bus listener is connected. The answer names no cause; the log line `readiness check failed` does. The result is cached for a short time. |

`myriarchd healthcheck` asks `/readyz` and the OpAMP endpoint of a running server and tells the result by its exit code (0
healthy, 1 not healthy, 2 wrong usage, 3 no answer). The container image has no shell, so this is its health check:
`["CMD", "/usr/local/bin/myriarchd", "healthcheck"]`. Without `--token-file` each run counts as one unauthorized connect in
`myriarch_opamp_connect_rejected_total`. See [Server behaviour](../design/opamp-server.md#health-check) for the flags.

## Scrape and alert with the Helm chart

The chart can render a Prometheus Operator `ServiceMonitor` and a `PrometheusRule`. Both are off by default and need the CRDs
of `monitoring.coreos.com` in the cluster:

```yaml
serviceMonitor:
  enabled: true
  interval: 30s
  labels: {}        # labels that your Prometheus uses to select ServiceMonitors
prometheusRule:
  enabled: true
  labels: {}        # for example release: kube-prometheus-stack
```

The ServiceMonitor scrapes the Service `<fullname>-metrics` (type `ClusterIP`, selected by the label
`app.kubernetes.io/component: metrics`), not the main Service. The rules select the series by `job` (the full name of the chart,
which the ServiceMonitor sets on the series by a relabeling, so that it does not change to the name of the metrics Service) and by
the namespace of the release, and `MyriarchReplicaNotReady` needs kube-state-metrics. A scrape configuration of your own takes `job` from the Service name (`<fullname>-metrics`); set `job` to the full name of the chart with a relabeling, so that these rules match. The chart is the only source of the rules. A cluster that applies rules with `kubectl` renders them with `helm template` (the
Prometheus Operator CRD `monitoring.coreos.com` must exist there) and applies the result:

```bash
helm template myriarch oci://ghcr.io/myriarch/charts/myriarch --version <version> --namespace myriarch \
  --set prometheusRule.enabled=true --set 'prometheusRule.labels.release=kube-prometheus-stack' \
  --show-only templates/prometheusrule.yaml | kubectl apply -f -
```

Use the release name, the namespace and `replicaCount` of your installation: the `job` and `namespace` selectors and the replica
threshold follow them. There is no dashboard.

## Alerts

| Alert | Severity | Fires when | First action |
|---|---|---|---|
| `MyriarchNoLeader` | critical | No replica holds the leader lock for 3 minutes (`max(myriarch_leader) < 1`). | Rollouts, GitOps sync and the release tracker stand still. Read the replica logs and check the database connection. A failover is bounded by `ha.leaderSessionTimeout` ([High availability](high-availability.md)). |
| `MyriarchMultipleLeaders` | critical | More than one replica reports the lock for 3 minutes (`sum(myriarch_leader) > 1`). | Check the connections of the replicas to the database. |
| `MyriarchReplicaNotReady` | warning | Fewer than `replicaCount` pods are available for 10 minutes. | `kubectl describe pod` and the logs; `/readyz` names its cause only in the log. |
| `MyriarchTargetDown` | warning | Prometheus cannot scrape a replica for 5 minutes. | Check `networkPolicy.metrics.from` and the ServiceMonitor. |
| `MyriarchAgentConnectionsDropped` | warning | OpAMP connections fall by more than 20 % within 15 minutes (with more than 5 before), for 5 minutes. | Check ingress timeouts, the network and a running rollout of the replicas. |
| `MyriarchConnectRejected` | warning | Connects are rejected with `rate_limited`, `rate_limited_ip` or `max_connections` for 10 minutes. | Raise `opamp.connectRatePerIp`, `opamp.connectRateLimit` or `opamp.maxConnectionsPerReplica`; many hosts behind one NAT share an address. |
| `MyriarchUnauthorizedConnects` | info | More than one unauthorized connect per second for 15 minutes. | Look for expired or revoked enrollment tokens in the audit log ([Troubleshooting](troubleshooting.md#agents-and-assignment)). |
| `MyriarchReleaseTrackerErrors` | warning | At least two failed or rate-limited polls within 3 hours, for 5 minutes. | Check `HTTPS_PROXY`, the GitHub token and the reachability of the API. Rollouts do not depend on the tracker. |
| `MyriarchGitOpsSyncFailing` | warning | A sync is `invalid` or `error` for 15 minutes. | Read `GET /api/v1/gitops/status`; see [Troubleshooting](troubleshooting.md#server-and-gitops). |
| `MyriarchGitOpsStale` | warning | No successful sync for 30 minutes, for another 10 minutes (40 minutes in all). | Check the Git server, the token and `gitops.path`. |
| `MyriarchRolloutFailed` | warning | A rollout moved to `failed` within 30 minutes. | Open the rollout in the UI; see [Troubleshooting](troubleshooting.md#rollouts). |
| `MyriarchNotificationsFailing` | info | A notification channel errors or drops, counted over 1 hour, for 10 minutes: one error keeps the alert firing for about an hour. | Check the webhook URL, the proxy and the reachability. |
| `MyriarchHousekeepingFailing` | info | A housekeeping run failed within 2 hours, for 10 minutes. | Retention is not applied; read the log of the leader. |

## Logs

The server logs with `log/slog` to standard error. The format is JSON by default (`telemetry.logFormat`: `json` or `text`)
and the level is `info` (`telemetry.logLevel`: `debug`, `info`, `warn` or `error`). Each line has `time`, `level` and `msg`
(English) plus attributes. Lines of the server components carry `replica`. The API error lines `request failed`, `service unavailable` and
`internal error` do not; find them by `request_id`. The access log line `http request` has `method`, `path`, `route`,
`status`, `bytes`, `duration_ms`, `remote`, `request_id` and, for an authenticated caller, `principal`; the `request_id` is
also the response header `X-Request-Id`. Lines about agents carry `agent_id` and lines about rollouts `rollout_id`.
`/healthz` and `/readyz` are logged at `debug`, or at `warn` when they answer with 5xx.
