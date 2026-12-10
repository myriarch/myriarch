# Watch and steer a rollout

Use when: "approve the next wave", "the rollout is paused or failed", "retry the failed hosts", "roll back", "abort the
rollout", "why does the rollout wait", "targets stay pending or in waiting_window", "undo a configuration change".
Role: `viewer` reads; `fleet_operator` for the six actions, `auditor` for the audit log (Available from v0.5.0).

## Check first

1. *Rollouts* (*Active only*), or `GET /api/v1/rollouts?fleet=<fleet>&kind=config&active=true` (`kind=version` for versions).
   `GET /api/v1/rollouts/<id>` shows `status`, `statusReason`, `currentWave`, `waves[]`, `counts` and `policy`.
   `GET /api/v1/rollouts/<id>/targets?status=failed&sort=activity` shows `lastError`, `attempts` and, for versions,
   `progress.phase`.
2. Rollout states: `pending`, `running`, `waiting_approval`, `paused`, `completed`, `failed`, `aborted`, `rolling_back`,
   `rolled_back`, `superseded`. Final are `completed`, `aborted`, `rolled_back` and `superseded`. `failed` is not final and
   blocks new rollouts of that fleet and kind. Waves count from 0 in the API and from 1 in the UI.
3. Target states differ: `pending`, `waiting_window`, `in_progress`, `verifying`, `succeeded`, `failed`, `skipped`,
   `cancelled`, `rolled_back`.

## Ask before

Every action. Name the fleet, the kind, from and to, and how many targets it touches. `abort` and `rollback` cannot be
undone.

## Steps

Any other state than the one listed answers 412.

| Action | Allowed from | Effect | UI |
|---|---|---|---|
| `pause` | `running` | `paused` | *Pause* |
| `resume` | `paused`, `pending` | `running`; after a threshold pause the failures so far count as accepted, nothing is retried | *Resume* |
| `approve` | a wave with `requireApproval` of a rollout that is not final; body with `wave` required | the wave starts | *Approve wave {{n}}*, *Approve* |
| `retry-failed` | `running`, `paused`, `failed` | `failed` and `skipped` targets go back to `pending`; a paused or failed rollout runs again and continues its waves | *Retry failed* |
| `rollback` | `running`, `paused`, `failed` (not `waiting_approval`, not `pending`) | `rolling_back`, then `rolled_back` | *Roll back* |
| `abort` | `pending`, `running`, `waiting_approval`, `paused`, `failed` | `aborted`; open and in-flight targets are cancelled, applied changes stay | *Abort*, then *Abort rollout* |

API: `POST /api/v1/rollouts/<id>/actions/pause`, `POST /api/v1/rollouts/<id>/actions/resume`,
`POST /api/v1/rollouts/<id>/actions/retry-failed`, `POST /api/v1/rollouts/<id>/actions/rollback` and
`POST /api/v1/rollouts/<id>/actions/abort`, each with the optional body `{"reason":"canary hosts are healthy"}`.
`POST /api/v1/rollouts/<id>/actions/approve` needs `{"wave":1,"reason":"canary hosts are healthy"}`. The UI dialogs ask for
*Reason (stored in the audit log)*. A browser session sends the CSRF header; an API token does not.

| State or symptom | Do |
|---|---|
| `waiting_approval` (*Approval required*, *Waiting for approval*) | Check the hosts of the wave, then `approve`; to stop, `abort` (pause and rollback are refused here) |
| `paused` with a threshold `statusReason` | Read the failed targets; fix Git (a new commit replaces the rollout), or fix the hosts and `retry-failed`, or `rollback`, or `abort`. `resume` only continues past the failures |
| `paused` by a person | `resume` |
| `pending` (the rollout) | `rollouts.autoStart` is off: `resume` starts it. A first wave with `requireApproval` goes to `waiting_approval` instead |
| `failed` | The fleet is blocked: `abort`, `rollback` or `retry-failed`; a fleet removed from Git needs `abort` |
| Targets stay `pending` while the rollout is `running` | The artifact still downloads or is verified (`GET /api/v1/artifacts?version=<version>`: `pending` or `downloading`; a `failed` download fails the targets, "artifact ... is not available", and `onFailure` applies: fix the source, then `retry-failed`); targets `in_progress` or `verifying` fill `maxConcurrent`; an offline agent waits for `offlineGracePeriod`, then it is `skipped`. Nothing to resume while it downloads |
| Targets in `waiting_window` (*Waiting for window*) | The maintenance window is closed; they wait without a deadline |
| Target `skipped`, offline | Configuration catches up when the host is back; `retry-failed` also resets skipped targets |
| Configuration target failed, "unhealthy during the health wait" | Often a version update on the same host: finish it, then `retry-failed` |
| `superseded` | A newer commit or version replaced it: follow the newer rollout of the fleet |

Configuration changes: compare the render hash before the merge (SKILL.md, "Write fleets"). The normal way back is
`git revert` and a merge, which replaces the active rollout. `rollback` contradicts Git and leaves the hosts in `drift`
until Git changes.

## Verify

`counts`: `succeeded` equals `total`; read `failed` and `skipped`. Also *Targets (agents)*, *Last error* and
*Policy snapshot*. *Audit log* or `GET /api/v1/audit?action=rollout.*` (the retry is audited as `rollout.retry_failed`).

## Recover

A rollout that completed with failed targets cannot be retried. A new commit with another hash, or the revert, reaches them
again. For versions, a new choice also does (*Clear the selection and choose again*, see
[version-update.md](version-update.md)). Notifications for `rollout.waiting_approval`, `rollout.paused` and
`rollout.failed` are set up in [upgrade-backup-monitor.md](upgrade-backup-monitor.md).

## Pages

- https://myriarch.dev/docs/concepts/rollouts/#states
- https://myriarch.dev/docs/concepts/rollouts/#operator-actions
- https://myriarch.dev/docs/concepts/rollouts/#failure-threshold-pause-and-rollback
- https://myriarch.dev/docs/concepts/rollouts/#when-do-rollouts-arise
- https://myriarch.dev/docs/concepts/rollouts/#live-progress-per-target
- https://myriarch.dev/docs/tasks/roll-out-a-config-change/
- https://myriarch.dev/docs/tasks/roll-out-a-config-change/#the-failure-path
- https://myriarch.dev/docs/operations/troubleshooting/#rollouts
