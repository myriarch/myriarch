# Update collectors to a newly approved version

Use when: "update the collectors to 0.167.0", "approve version X for the fleet", "choose a version in the UI", "the fleet is on
hold", "clear the version choice", "which collectors still run the old version". Role: `fleet_operator` for choose, clear and the
rollout actions and `auditor` for the audit check (Available from v0.5.0; before that `operator`); `viewer` for the other checks; write access to the GitOps repository for the
cleanup. Do [version-frame.md](version-frame.md) first: the release, the frame in Git, the executor, the policy, prefetch and the component list.

## Ask before

Acknowledging, refreshing, prefetching (it downloads the archive of every platform it names), pushing the frame, a Git
version change (name the fleet, the version and the collectors it updates), the component list or the cleanup, choosing
(name the fleet, the version, `agentsToUpdate` and the policy), every rollout action, clearing a choice (the Git version can
be a downgrade), deleting an artifact.

## Choose

UI: the fleet page, section *Target version*, button *Update to version {{version}}* (*Update version* when nothing is
selectable), the reason in *Reason (stored in the audit log)*, then *Update to {{version}}*. The release page offers the same
button for the fleets whose frame allows it. API: `POST /api/v1/fleets/<fleet>/actions/select-version` with
`{"version":"0.167.0","reason":"canary first","expectedTargetVersion":"0.166.0"}`. The reason has at most 500 characters and is
required when the frame sets `requireReason`. The call waits up to 10 seconds for the plan; read `message`:

- `planned: true` with `rolloutId` and `targets`: the rollout exists.
- `planned: true` without `rolloutId`: no collector of the fleet needs an update.
- `planned: false`: the leader has not planned the fleet yet and the rollout follows, or the selection was replaced or removed
  before it was planned.
- Choosing the current target changes nothing.

Errors: 409, the target changed meanwhile (read it again); 412, `allowed` is false (check 3 of
[version-frame.md](version-frame.md)); 422 with `issues[].code`: https://myriarch.dev/docs/concepts/fleets/#api-permission-and-audit.

## The waves

With [operate-rollouts.md](operate-rollouts.md): `GET /api/v1/rollouts?fleet=<fleet>&kind=version&active=true`;
`GET /api/v1/rollouts/<id>/targets?wave=0` shows `progress.phase` per collector. Before an approval the canary collectors report
0.167.0 and are healthy, and the component list is saved. `{"wave":1}` is *Approve wave 2* in the UI.

## Verify

The rollout is `completed`; `GET /api/v1/agents/facets?kind=collector&fleet=<fleet>` lists only 0.167.0. Offline collectors are
`skipped` and join a later rollout when they come back. *Outdated only* on *Agents* means below the newest stable release, not
below the fleet target.

## Cleanup

A merge request: one commit sets `spec.collector.version: 0.167.0` (the UI choice is deleted; Git now names what runs, so no
rollout follows) and narrows the frame if wanted. Never narrow the frame below an active choice: it becomes invalid and puts the
fleet on hold. Check `status.versionTarget.source` is `git` and the audit entry `fleet.version.superseded` with
`GET /api/v1/audit?targetType=fleet&targetId=<fleet>`. Old artifacts leave the cache above `artifacts.maxCacheBytes`, least
recently used first; `DELETE /api/v1/artifacts/<id>` removes one now.

## Recover

- Failed targets: read `lastError`, fix the cause, then *Retry failed*. The updater does not take the same version again for
  `failedRetryBackoff` (10 minutes). Choosing the same version again changes nothing. *Clear the selection and choose again*
  opens the clear dialog; the choice made after it is new and brings back the hosts whose targets ended before it.
- (Available from v0.5.0) The updater retries a refused connection, a header timeout and the answers 429, 502, 503 and 504
  for a few minutes by itself, and tries a download that was cut in the middle again after one minute. A target that fails
  after that names the cause and the attempts in `lastError`: fix the server or the mirror, then *Retry failed*.
- Clear a choice: *More actions* > *Clear selection*; in *Clear the UI selection?* fill in *Reason (stored in the audit log)*,
  then select *Clear selection*. API: `POST /api/v1/fleets/<fleet>/actions/clear-version-selection` with
  `{"reason":"rolled back"}`. Without a reason, a frame with `requireReason` answers 422 `reason_required`. The Git version
  applies until a new choice. After a rollback the UI choice stays active: clear it this way.
- *On hold*: *Select another version* or *Clear selection (Git target applies)*; widening the frame does not bring the old
  choice back. The Git version can be a downgrade.
- A host refuses an offer that the server made: the limits in `updater.yaml` on the host win over the server. `update.minimumVersion`
  is a floor; `update.allowDowngrade` (default `false`) accepts only forward updates and the one step back to the previous version, `true` allows older versions;
  `collector.keepVersions` (default 2) is how many installed versions stay for that step back. The frame's `allowDowngrade` is
  another setting. The updater reads the file only at start: change it (ask first), restart the updater (`systemctl restart myriarch-updater`, or `myriarch-updater stop` and `myriarch-updater start`), then *Retry failed*.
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
