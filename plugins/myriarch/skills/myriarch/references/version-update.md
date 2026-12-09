# Update collectors to a newly approved version

Use when: a new collector version is out, "update the collectors to 0.163.1", "approve version X for the fleet", "allow a
version in Git", "choose a version in the UI", "the fleet is on hold", "clear the version choice", "which collectors still
run the old version". Role: `viewer` for the checks; `operator` for refresh, acknowledge, prefetch, choose, clear and the
rollout actions; write access to the GitOps repository for the frame and the cleanup.

## Check first

1. `GET /api/v1/system/info`: `version`, `features.releases`, `features.gitops`. `GET /api/v1/auth/me`: `role`.
2. `GET /api/v1/fleets/<fleet>`: `status.versionTarget.source` (`git`, `ui`, `hold` or `none`), `status.versions`,
   `status.activeRollouts`.
3. `GET /api/v1/fleets/<fleet>/version-options`: `allowed`, `notAllowedCode` (`selection_disabled`, `no_executor`,
   `blocking_rollout`), `target.version`, `versionPolicy`, `options[]` (`selectable`, `reasonCode`, `agentsToUpdate`,
   `breakingCount`) and `platforms[]` (`os`, `arch`, `agents`).
4. A version rollout of the fleet in `failed` or `rolling_back` blocks the choice (412) and new version rollouts of the fleet. Resolve it with
   [operate-rollouts.md](operate-rollouts.md) first.

## Ask before

Acknowledging, refreshing, prefetching (it downloads the archive of every platform it names), pushing the frame, a Git
version change (name the fleet, the version and the collectors it updates), the component list or the cleanup, choosing
(name the fleet, the version, `agentsToUpdate` and the policy), every rollout action, clearing a choice (the Git version can
be a downgrade), deleting an artifact.

## Steps

1. **The release.** *Releases*, the version: *Breaking changes*, *Deprecations*, *Fleets behind*; *Compare* for a range.
   API: `GET /api/v1/releases/latest?distribution=otelcol-contrib`, `GET /api/v1/releases/compare?from=0.162.0&to=0.163.1`
   (the whole range, not only the components that the blueprints use: hold it against the rendered configuration, `myrctl
   render`). Not listed yet: *Check now* or `POST /api/v1/releases/actions/refresh` (one poll, answer 202; the log line
   `pausing release polling` is GitHub's rate limit, see the troubleshooting page below). Without a working tracker only listed
   versions are selectable (https://myriarch.dev/docs/operations/air-gapped/#release-tracker). Skip 0.163.0 (no archives).
   *Acknowledge* or `POST /api/v1/releases/otelcol-contrib/0.163.1/actions/acknowledge` hides the notice, changes no fleet.
2. **The frame in Git** (a merge request). The frame has exactly one of `versionRange` and `versions`, else
   `selection_invalid`. Widen the range (for example `">=0.162.0, <=0.163.1, !=0.163.0"`) or add to the list. A version that the
   tracker does not know (`unknown_version`) needs the list: replace the range with `versions: [0.162.0, 0.163.1]`.
   `spec.collector.version` must stay inside the frame, and `selection.enabled: true` needs an executor other than `none`.
   The template fleets have no `selection` block; add it in this merge request. Nothing else goes into it: never a
   configuration change next to a version change. `myrctl validate --strict --components <list> config` exits 0. After the
   merge, `GET /api/v1/gitops/status` shows `state: ok` and version-options lists 0.163.1 as `selectable`. Without the UI:
   set `spec.collector.version: 0.163.1` in Git instead (inside the frame); the merge starts the version rollout and deletes
   an active UI choice.
3. **The executor is ready** (checks only). `updater`: every collector of the fleet has `hasUpdater: true` in
   `GET /api/v1/agents?fleet=<fleet>&kind=collector`, and `agent.updater.online: true` (and `agent.updater.ambiguous` not true) in
   `GET /api/v1/agents/<id>`. Otherwise its target fails with "no myriarch-updater linked to this collector" or
   "myriarch-updater offline". On a host, `myriarch-updater status -c /etc/myriarch/updater.yaml` prints the installed
   versions and the supervisor link. `webhook` and `awx`: allowed hosts and secrets,
   https://myriarch.dev/docs/concepts/executors/#allowed-hosts and https://myriarch.dev/docs/concepts/executors/#secrets.
   `manual` installs nothing and waits for the reported version up to `applyTimeout`. `gitops-pr` is experimental:
   https://myriarch.dev/docs/concepts/executors/#gitops-pull-request. `none`: no version rollouts; stop.
4. **The policy.** A choice in the UI uses `selection.rolloutPolicy`, else `spec.rollout.versionPolicy`; a version set in
   Git uses `versionPolicy`. Without one, a Git policy named `default` applies, else the built-in policy. Version-options
   names it in `versionPolicy`. Read it with `GET /api/v1/rollout-policies/<name>`; change it with
   [rollout-policies.md](rollout-policies.md) before the choice.
5. **Prefetch** (`updater` only). *Artifacts* > *Prefetch* > *Download and verify*, or `POST /api/v1/artifacts/actions/prefetch`
   with `{"distribution":"otelcol-contrib","version":"0.163.1","platforms":["linux/amd64"]}`. Build the `"<os>/<arch>"`
   strings from the `platforms` of version-options. Without them the server uses `artifacts.prefetchPlatforms`, else the
   platforms of the connected collectors, else it answers 422. Wait until `GET /api/v1/artifacts?version=0.163.1` shows
   every platform `ready` with `signatureVerified: true`. The leader prefetches the target of `updater` fleets every 10
   minutes anyway; this step shows errors before any host waits. A failed download fails the targets; one that still runs
   keeps them `pending`. Without internet: https://myriarch.dev/docs/operations/air-gapped/#artifact-mirror.
6. **The component list.** The template validates against `ci/components-otelcol-contrib-<version>.json` and `COMPONENTS`;
   only the 0.162.0 list ships. Keep the old list until a collector runs the new version. After the canary wave, save
   `GET /api/v1/agents/<id>/components` of a canary collector as `ci/components-otelcol-contrib-0.163.1.json`, point
   `COMPONENTS` at it and validate before you approve the next wave.
7. **Choose.** UI: the fleet page, section *Target version*, button *Update to version {{version}}* (*Update version* when
   nothing is selectable), the reason in *Reason (stored in the audit log)*, then *Update to {{version}}*. The release page
   offers *Update to version {{version}}* for the fleets whose frame allows it. API:
   `POST /api/v1/fleets/<fleet>/actions/select-version` with
   `{"version":"0.163.1","reason":"canary first","expectedTargetVersion":"0.162.0"}`. The reason has at most 500
   characters and is required when the frame sets `requireReason`. The call waits up to 10 seconds for the plan; read
   `message`:
   - `planned: true` with `rolloutId` and `targets`: the rollout exists.
   - `planned: true` without `rolloutId`: no collector of the fleet needs an update.
   - `planned: false`: the leader has not planned the fleet yet and the rollout follows, or the selection was replaced or
     removed before it was planned.
   - Choosing the current target changes nothing.

   Errors: 409, the target changed meanwhile (read it again); 412, `allowed` is false (check 3); 422 with `issues[].code`:
   https://myriarch.dev/docs/concepts/fleets/#api-permission-and-audit.
8. **The waves**, with [operate-rollouts.md](operate-rollouts.md): `GET /api/v1/rollouts?fleet=<fleet>&kind=version&active=true`;
   `GET /api/v1/rollouts/<id>/targets?wave=0` shows `progress.phase` per collector. Before an approval the canary collectors
   report 0.163.1 and are healthy, and step 6 is done. `{"wave":1}` is *Approve wave 2* in the UI.

## Verify

The rollout is `completed`; `GET /api/v1/agents/facets?kind=collector&fleet=<fleet>` lists only 0.163.1. Offline collectors
are `skipped` and join a later rollout when they come back. *Outdated only* on *Agents* means below the newest stable
release, not below the fleet target.

**Cleanup** (a merge request): one commit sets `spec.collector.version: 0.163.1` (the UI choice is deleted; Git now names
what runs, so no rollout follows) and narrows the frame if wanted. Never narrow the frame below an active choice: it
becomes invalid and puts the fleet on hold. Check `status.versionTarget.source` is `git` and the audit entry
`fleet.version.superseded` with `GET /api/v1/audit?targetType=fleet&targetId=<fleet>`. Old artifacts leave the cache above
`artifacts.maxCacheBytes`, least recently used first; `DELETE /api/v1/artifacts/<id>` removes one now.

## Recover

- Failed targets: read `lastError`, fix the cause, then *Retry failed*. The updater does not take the same version again
  for `failedRetryBackoff` (10 minutes). Choosing the same version again changes nothing. *Clear the selection and choose
  again* opens the clear dialog; the choice made after it is new and brings back the hosts whose targets ended before it.
- Clear a choice: *More actions* > *Clear selection*; in *Clear the UI selection?* fill in *Reason (stored in the audit log)*,
  then select *Clear selection*. API: `POST /api/v1/fleets/<fleet>/actions/clear-version-selection` with
  `{"reason":"rolled back"}`. Without a reason, a frame with `requireReason` answers 422 `reason_required`. The Git version
  applies until a new choice. After a rollback the UI choice stays active: clear it this way.
- *On hold*: *Select another version* or *Clear selection (Git target applies)*; widening the frame does not bring the old
  choice back. The Git version can be a downgrade; the updater goes back one step only unless the host policy allows it.
- History: *History* on the fleet page, *Open in audit log*.

## Pages

- https://myriarch.dev/docs/tasks/roll-out-a-collector-version/
- https://myriarch.dev/docs/tasks/upgrade-collectors-on-many-hosts/
- https://myriarch.dev/docs/tasks/track-releases-and-notify/#what-the-tracker-does
- https://myriarch.dev/docs/concepts/fleets/#target-version-from-the-ui-within-the-git-frame
- https://myriarch.dev/docs/concepts/fleets/#conflict-rules
- https://myriarch.dev/docs/concepts/executors/#updater
- https://myriarch.dev/docs/operations/troubleshooting/#rollouts
- https://myriarch.dev/docs/reference/gitops-schema/#fleet
