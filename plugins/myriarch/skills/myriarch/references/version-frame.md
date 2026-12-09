# Check the release and the frame for a collector version

Use when: before a version update: "is 0.167.0 out", "what breaks in it", "allow a version in Git", "the version is not
selectable", "prefetch the archive", "the component list". Role: `viewer` for the checks; `fleet_operator` for refresh and acknowledge (Available from v0.5.0; before that `operator`); `operator` for prefetch;
write access to the GitOps repository. The choice, the waves and what to ask: [version-update.md](version-update.md).
Ask before: acknowledging, refreshing, prefetching (it downloads the archive of every platform it names), pushing the frame
(name the fleet, the version and the collectors it updates) and changing the component list.

## Check first

1. `GET /api/v1/system/info`: `version`, `features.releases`, `features.gitops`. `GET /api/v1/auth/me`: `role`.
2. `GET /api/v1/fleets/<fleet>`: `status.versionTarget.source` (`git`, `ui`, `hold` or `none`), `status.versions`,
   `status.activeRollouts`.
3. `GET /api/v1/fleets/<fleet>/version-options`: `allowed`, `notAllowedCode` (`selection_disabled`, `no_executor`,
   `blocking_rollout`), `target.version`, `versionPolicy`, `options[]` (`selectable`, `reasonCode`, `agentsToUpdate`,
   `breakingCount`) and `platforms[]` (`os`, `arch`, `agents`).
4. A version rollout of the fleet in `failed` or `rolling_back` blocks the choice and new version rollouts (412): resolve it
   with [operate-rollouts.md](operate-rollouts.md) first (abort it, or retry its failed targets).

## The release

*Releases*, then the version (the page `/releases/otelcol-contrib/<version>`): *Breaking changes*, *Deprecations*,
*Fleets behind*; *Compare* for a range. API: `GET /api/v1/releases/latest?distribution=otelcol-contrib`,
`GET /api/v1/releases/compare?from=0.166.0&to=0.167.0` (the whole range, not only the components that the
blueprints use: hold it against the rendered configuration, `myrctl render`). Not listed yet: *Check now* or
`POST /api/v1/releases/actions/refresh` (one poll, answer 202; the log line `pausing release polling` is GitHub's rate limit,
see the troubleshooting page below). Without a working tracker only listed versions are selectable
(https://myriarch.dev/docs/operations/air-gapped/#release-tracker). Skip 0.163.0 (no archives).
*Acknowledge* or `POST /api/v1/releases/otelcol-contrib/0.167.0/actions/acknowledge` hides the notice, changes no fleet.
The release page offers *Update to version {{version}}* for the fleets whose frame allows it (see
[version-update.md](version-update.md)).

## The frame in Git

A merge request. The frame has exactly one of `versionRange` and `versions`, else `selection_invalid`. Widen the range or add to the list. A version that the tracker does not know (`unknown_version`)
needs the list: replace the range with `versions: [0.166.0, 0.167.0]`.

```yaml
apiVersion: myriarch.dev/v1alpha1
kind: Fleet
metadata:
  name: linux-hosts
  description: Linux hosts, updates through the myriarch-updater
spec:
  displayName: Linux hosts
  priority: 100
  selector:
    matchAttributes:
      os.type: linux
    matchExpressions:
      - key: site.type
        operator: In
        values: [datacenter, office]
  blueprint: linux-host
  parameters:
    gatewayEndpoint: gateway.example.com:4317
  collector:
    distribution: otelcol-contrib
    version: 0.166.0
  update:
    executor: updater
    selection:
      enabled: true
      versionRange: ">=0.166.0, <=0.167.0"
      requireReason: true
  rollout:
    configPolicy: canary-then-all
    versionPolicy: version-canary-then-all
```

`spec.collector.version` (here the Git version 0.166.0 of the template fleet; keep your own) must stay inside the frame, and
`selection.enabled: true` needs an executor other than `none`. The `updater` template fleets have the block commented out (Available from v0.5.0); uncomment it in your
fleet file in this merge request, and change nothing else: never a configuration change next to a version change. `myrctl validate --strict --components <list> config` exits 0. After the merge, `GET /api/v1/gitops/status`
shows `state: ok` and version-options lists 0.167.0 as `selectable`. Without the UI: set `spec.collector.version: 0.167.0` in
Git instead (inside the frame); the merge starts the version rollout and deletes an active UI choice.

## The executor is ready

`updater`: every collector of the fleet has `hasUpdater: true` in `GET /api/v1/agents?fleet=<fleet>&kind=collector`, and
`agent.updater.online: true` (`agent.updater.ambiguous` not true) in `GET /api/v1/agents/<id>`; otherwise its target fails with
"no myriarch-updater linked to this collector" or "myriarch-updater offline". On a host,
`myriarch-updater status -c /etc/myriarch/updater.yaml` prints the installed versions and the supervisor link. `webhook` and
`awx`: allowed hosts and secrets, https://myriarch.dev/docs/concepts/executors/#allowed-hosts and
https://myriarch.dev/docs/concepts/executors/#secrets. `manual` installs nothing and waits for the reported version up to
`applyTimeout`. `gitops-pr` is experimental: https://myriarch.dev/docs/concepts/executors/#gitops-pull-request. `none`: no version rollouts; stop.

## The policy

A choice in the UI uses `selection.rolloutPolicy`, else `spec.rollout.versionPolicy`; a version set in Git uses
`versionPolicy`. Without one, a Git policy named `default` applies, else the built-in policy; version-options names it in
`versionPolicy`. Read it
with `GET /api/v1/rollout-policies/<name>`; change it with [rollout-policies.md](rollout-policies.md) before the choice.

## Prefetch

`updater` only. *Artifacts* > *Prefetch* > *Download and verify*, or `POST /api/v1/artifacts/actions/prefetch` with
`{"distribution":"otelcol-contrib","version":"0.167.0","platforms":["linux/amd64"]}`. Build the `"<os>/<arch>"` strings from
the `platforms` of version-options. Without them the server uses `artifacts.prefetchPlatforms`, else the platforms of the
connected collectors, else it answers 422. Wait until `GET /api/v1/artifacts?version=0.167.0` shows every platform `ready`
with `signatureVerified: true`. The leader prefetches the target of `updater` fleets every 10 minutes anyway; this step shows
errors before any host waits. A failed download fails the targets; one that still runs keeps them `pending`. Without
internet: https://myriarch.dev/docs/operations/air-gapped/#artifact-mirror.

## The component list

The template validates against `ci/components-otelcol-contrib-<version>.json` and `COMPONENTS`; only the 0.166.0 list ships.
Keep the old list until a collector runs the new version. After the canary wave, save `GET /api/v1/agents/<id>/components` of a
canary collector as `ci/components-otelcol-contrib-0.167.0.json`, point `COMPONENTS` at it and validate before the next wave.
