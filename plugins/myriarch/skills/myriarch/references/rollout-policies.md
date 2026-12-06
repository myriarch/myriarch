# Plan rollout policies

Use when: "canary first", "waves with approval", "only update in a maintenance window", "stop after one failure", "how long
will a rollout take", "write a rollout policy", "mark canary hosts", "which policy does this fleet use".
Role: write access to the GitOps repository; `viewer` to read the live policies.

## Check first

1. Which policy applies. Configuration uses `spec.rollout.configPolicy`; a version set in Git uses
   `spec.rollout.versionPolicy`; a choice in the UI uses `update.selection.rolloutPolicy`, else `versionPolicy`. A fleet
   without a name gets a Git policy named `default`, else the built-in policy: one wave `all`, `maxConcurrent` 50,
   `healthWait` 60s, `offlineGracePeriod` 15m, `maxFailed` 1, `onFailure: pause`, and `applyTimeout` 30m for versions or
   10m for configuration.
2. How many hosts the fleet has, how canary hosts are marked (Inventory `labels`, or the labels of the enrollment token),
   and the time zones of the sites (`site.timezone`).

## Ask before

Pushing the change.

## Steps

Write the RolloutPolicy in `config/policies/` and the Inventory entry, and name the policy in the fleet. Then run
`myrctl validate --strict --components <list> config` and `myrctl render`, and open a merge request. A policy change alone
starts no rollout, and running rollouts keep their snapshot (*Policy snapshot*). A new Inventory label that a fleet selector
reads moves hosts: see [hosts-and-agents.md](hosts-and-agents.md).

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: RolloutPolicy
metadata:
  name: three-waves
spec:
  waves:
    - name: canary
      selector:
        matchAttributes:
          labels.wave: canary
    - name: quarter
      percent: 25
      requireApproval: true
    - name: rest
      percent: 100
      requireApproval: true
  maxConcurrent: 5
  healthWait: 5m
  applyTimeout: 30m
  offlineGracePeriod: 30m
  failureThreshold:
    maxFailed: 1
  onFailure: pause
  defaultTimezone: UTC
  maintenanceWindows:
    - {days: [Mon, Tue, Wed, Thu], start: "21:00", end: "05:00"}
```

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: Inventory
metadata:
  name: waves
spec:
  entries:
    - match:
        site.id: site-001
      labels:
        wave: canary
```

Rules:

1. A selector wave takes every matching host: keep the canary label on a few hosts. A selector that matches nobody skips
   the wave and its approval.
2. `percent` is cumulative over all targets, rounded up, and must increase strictly. A last wave below 100, or a selector
   wave last, gets an implicit `rest` wave without approval: add an explicit last wave when approval is wanted.
3. `failureThreshold` counts per wave. `maxFailed` and `maxFailedPercent` combine with OR; both 0 means `maxFailed: 1`.
4. `onFailure: rollback` suits configuration; `pause` suits versions, because the updater restores the host itself.
5. Durations use Go syntax (`30s`, `5m`, `1h30m`). The Quickstart values (`healthWait: 30s`, `maxConcurrent: 0`) are for
   demos. A wave lasts at least `ceil(hosts / maxConcurrent) * healthWait`.
6. Maintenance windows gate only the start of a target. Quote times (`"21:00"`, `"00:00"` for midnight; `9:00` and `24:00`
   are invalid). `days` names the day a window begins. A closed window waits without a deadline. Set `defaultTimezone` to an
   IANA name, never `Local`: it passes validation but the engine refuses it.

## Verify

`GET /api/v1/rollout-policies/<name>`. *Fleets* > *Rollout policies*: *Waves*, *Maintenance windows*, *Used by*.
`GET /api/v1/gitops/status` shows `state: ok`.

## Recover

An invalid policy is never applied (`policy_not_found`, `wave_invalid`, `selector_invalid` (a wave selector), `window_invalid`, `policy_invalid`, with file and
line). Fix it and push.

## Pages

- https://myriarch.dev/docs/reference/gitops-schema/#rolloutpolicy
- https://myriarch.dev/docs/reference/gitops-schema/#inventory
- https://myriarch.dev/docs/concepts/rollouts/#which-policy-a-fleet-uses
- https://myriarch.dev/docs/concepts/rollouts/#waves
- https://myriarch.dev/docs/concepts/rollouts/#health-wait
- https://myriarch.dev/docs/concepts/rollouts/#maintenance-windows
- https://myriarch.dev/docs/concepts/inventory/
