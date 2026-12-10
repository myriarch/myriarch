# Find hosts and inspect them

Use when: "which hosts run version X", "find the hosts of a site", "why does this host run the wrong configuration",
"compare the configuration of a host", "what does the collector report", "show the events of a host", "preview a blueprint
for a host", "who changed what", "save this filter". Role: `viewer` for everything but the audit log; `auditor` for the
audit log (Available from v0.5.0; before that `operator`).

## Ask before

Saving a filter with *Share with all users* (every user sees it), deleting a saved filter.

## Steps

1. **Overview.** *Overview*, or `GET /api/v1/stats/overview` (`agents`, `versions`, `outdated`, `configSync`, `fleets`,
   `unassigned`, `activeRollouts`, `gitops`).
2. **Find hosts.** *Agents*: *Search*, *Version state*, *Operating system*, *Site type*, *Country*, *Attribute (key=value)*,
   *Outdated only* (below the newest stable release, not below the fleet target). API: `GET /api/v1/agents` with `q`,
   `kind`, `status`, `healthy`, `fleet`, `unassigned`, `version`, `outdated`, `os`, `attr` (`key=value`, `labels.<key>` for
   labels; the same key twice is OR, different keys AND) and `configSync`. `GET /api/v1/agents/facets` takes the same filters
   and counts the values (`total`, `versions`, `fleets`, `configSync`, ...). *Saved filters* > *Save current filter …*;
   *Share with all users* shows it to every user. API: `GET /api/v1/saved-filters`, `POST /api/v1/saved-filters` with
   `{"name":"office-hosts","page":"agents","query":{"attr":"site.type=office"}}` (the query holds parameters of
   `GET /api/v1/agents`), and `DELETE /api/v1/saved-filters/<id>` (an own filter).
3. **One host.** Its page has the tabs *Overview*, *Health*, *Configuration*, *Components*, *Events* and *Rollouts*.
   *Configuration* shows *Desired*, *Assigned* and *Effective (from agent)*, and *Compare with* in *Side by side* or
   *Diff*. API: `GET /api/v1/agents/<id>` (`agent.assignment.fleetName`, `configSync`, `agent.updater`, `agent.enrollmentTokenId`);
   `GET /api/v1/agents/<id>/desired-config?which=desired` (or `which=assigned`); `GET /api/v1/agents/<id>/effective-config`
   (what the collector reports, with credentials redacted on the server for every role; `redacted: true` when a value was replaced; 404 for an OpAMP Bridge);
   `GET /api/v1/agents/<id>/components`; `GET /api/v1/agents/<id>/events?limit=50` (newest first, `before` pages back).
   `configSync` is `in_sync`, `pending` (offered, applying or offline), `failed` (the collector reported FAILED; the hash is
   not offered again until a resync, see [hosts-and-agents.md](hosts-and-agents.md); a later `applied` for it ends the mark
   (Available from v0.5.0)), `drift` (desired differs from
   assigned: a rollout has not reached the host, or it was rolled back, see [operate-rollouts.md](operate-rollouts.md)) or
   `none`.
4. **Preview a configuration.** *Blueprints*, the blueprint, *Render preview*: *Attributes* or *Agent*, *Override
   parameters*, *Render*. API: `POST /api/v1/blueprints/<name>/render` with `{"agentId":"<id>"}`, or
   `{"attributes":{"os.type":"linux","site.type":"office"},"fleet":"linux-hosts"}`; no side effects. It renders the applied
   revision; for a change before the merge use `myrctl render` (SKILL.md, "Write fleets").
5. **Fleets, policies and executors.** *Fleets* with the tabs *Fleets*, *Rollout policies*, *Executors* and *Which fleet?*:
   `GET /api/v1/fleets`, `GET /api/v1/fleets/<fleet>`, `GET /api/v1/rollout-policies`, `GET /api/v1/executors`. The objects
   of the applied revision: *GitOps* > *Objects*, or `GET /api/v1/gitops/objects`.
6. **Audit log** (`auditor`). *Audit log*: *Actor*, *Action*, *Target type*, *Target ID*, *From*, *To*. API:
   `GET /api/v1/audit?action=fleet.version.*&from=<RFC 3339 time>` with `actor`, `action` (a trailing `*` matches a prefix),
   `targetType`, `targetId`, `from` and `to`.

## Pages

- https://myriarch.dev/docs/concepts/agents/#the-attribute-view
- https://myriarch.dev/docs/concepts/agents/#assigned-desired-and-failed-configuration
- https://myriarch.dev/docs/concepts/blueprints/#rendering
- https://myriarch.dev/docs/concepts/fleets/#assignment-and-priority
- https://myriarch.dev/docs/tasks/manage-many-collectors/#8-audit
- https://myriarch.dev/docs/reference/api/agents/
- https://myriarch.dev/docs/reference/api/audit/
- https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment
