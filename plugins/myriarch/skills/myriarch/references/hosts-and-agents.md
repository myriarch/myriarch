# Enroll, place, fix and remove hosts

Use when: "add a host", "create an enrollment token", "which fleet will this host join", "the host is unassigned", "move
hosts to another fleet", "a cloned VM", "the instance uid is bound to another credential", "restart or resync a collector",
"revoke an enrollment token", "a token leaked", "remove a host". Role: `admin` for enrollment tokens and re-enrolling;
`viewer` to render install commands and check the fleet; `fleet_operator` to restart and resync agents, `operator` to forget them (Available from v0.5.0).

## Check first

1. Install commands need an https `server.publicUrl`. With `opamp.requireClientCert` on, the server gives none: use the
   manual path (https://myriarch.dev/docs/tasks/connect-a-host/#the-manual-path). Never turn mutual TLS off to get commands.
2. A fleet for the host (`GET /api/v1/fleets`) with a target version: `spec.collector.version` in Git
   ([gitops-files.md](gitops-files.md)) or a choice in the UI. Without one, the server refuses the install plan and the
   installer ends with `plan_rejected` (`no_target_version`).
3. The support level of the platform: https://myriarch.dev/docs/operations/tested-platforms/.
4. The network path: the host reaches the server on TCP 443 (the port of `server.publicUrl`) and, without a trusted root file,
   `tuf-repo-cdn.sigstore.dev`; the manual path also needs GitHub or a mirror
   (https://myriarch.dev/docs/operations/network-and-firewall/#from-managed-hosts).

## Ask before

Creating a token. Revoking a token: name the agents that it disconnects (`agent.enrollmentTokenId` of `GET /api/v1/agents/<id>`;
the list does not carry it). Running an installer, `--uninstall` or `--purge`. Restarting or resyncing an agent: name the
host. Re-enrolling or forgetting an agent. A change that moves hosts to another fleet: say how many; it applies the new
configuration at once, without waves.

## Steps

1. **Enrollment token** (`admin`). The user creates it: *Settings* > *Tokens* > *Enrollment tokens* > *Create token*: a name,
   *Add label*, *Expiry date (optional)*; then *Token created*, *I have saved the token*, *Add host with this token*. API:
   `POST /api/v1/enrollment-tokens` with `{"name":"sites-north","labels":{"wave":"canary"}}` returns the secret (prefix
   `myre_`) once; the rule of [production-install.md](production-install.md) applies (the user's shell, or straight into a
   file). `GET /api/v1/enrollment-tokens` lists the tokens (`useCount`, `lastUsedAt`, `revokedAt`). Token labels become
   `labels.<key>` for fleet selectors and waves.
2. **Which fleet.** *Fleets* > *Which fleet?* > *Enter attributes* or *Existing agent* > *Check assignment*: *Assigned to* or
   *No fleet matches*. API: `POST /api/v1/fleets/match` with
   `{"attributes":{"os.type":"linux","site.type":"datacenter","site.id":"site-001","labels.wave":"canary"}}`. For an
   enrolled host send `{"agentId":"<id>"}`: the check uses its own labels, token labels included. The answer has `fleet`,
   `candidates`, `error` and `inventoryLabels`. Two fleets with the same highest priority leave the host unassigned, and
   `error` names them. The check in the *Add host* dialog ignores token labels and the host name.
3. **Add host.** *Agents* > *Add host*: *Site type*, *Site ID*, *Fleet (optional)*, *More site attributes*; *Token from a
   file* or *Token in the command*; *CA file on the host (optional)* (Available from v0.4.0); *Show commands*, *Copy
   command*. A `viewer` may render the commands. The dialog checks the fleet per platform and warns with *No fleet matches
   some of the platforms* (Available from v0.4.0), but shows the commands anyway. A command with *Token in the command*
   holds the secret: the user copies and runs it, the agent never copies it. The first host of a platform makes the server
   download about 112 MB; the installer waits up to 15 minutes. The user runs the command on the host. API: `POST /api/v1/install/commands`
   renders the commands; `GET /api/v1/install/bundles` shows the installer bundles of the server and their state.
4. **Move hosts.** Hosts move to another fleet when what the selectors see changes: a fleet `selector` or `priority`, an
   Inventory entry, or a new token with other labels. A moved host gets the configuration of its new fleet at once, without
   waves. Count the hosts before the merge request: `GET /api/v1/agents/facets?attr=site.type=office` (`total`; `fleets`
   shows where they are now). `POST /api/v1/fleets/match` checks one host against the applied revision, not against the
   merge request.
5. **Fix** (`fleet_operator`). *Restart* (*Restart collector?*: no telemetry is sent while it restarts) or
   `POST /api/v1/agents/<id>/actions/restart`; 412 for an offline agent, an OpAMP Bridge or a collector that does not accept restarts.
   *Resync* (*Trigger resync?*: the failed hash is cleared, the desired configuration is sent again and the full state is
   requested) or `POST /api/v1/agents/<id>/actions/resync`. Cloned machines: empty the identity before imaging. "The
   instance uid is bound to another credential" means the host presents another token or certificate than at its first
   registration. An `admin` releases the binding with `POST /api/v1/agents/<id>/actions/reenroll` (API only; answer 202; the
   next connection with a valid credential claims the agent).
6. **Revoke a token** (`admin`). *Revoke* > *Revoke token?*, or `DELETE /api/v1/enrollment-tokens/<id>`. Revoking
   disconnects every agent that uses the token at once (audit `agent.disconnect`); an expired token is caught within a
   minute. These agents stay offline until they present a token that the server accepts. A host that presents a new token is
   refused ("the instance uid is bound to another credential") until an `admin` re-enrolls its agent. With
   `opamp.autoRebindOnTokenRotation: true`, it is refused until the old token is revoked or expired, and then moved to the
   new one (audit `agent.rebind`). Revoke a token only after its hosts were re-enrolled with another one, unless it leaked.
   The rules in full: https://myriarch.dev/docs/operations/authentication/#63-rotation.
7. **Remove.** On the host, in the root shell and the directory of the downloaded and verified installer
   (https://myriarch.dev/docs/tasks/connect-a-host/#2-download-and-verify-the-installer; a host installed with the one
   command keeps no copy, so download and verify it first): `./deploy/scripts/install-linux.sh --uninstall` removes the
   services and keeps the data in `/var/lib/otelcol`; `--uninstall --purge` deletes that as well, including the identity. On Windows use
   `-Uninstall` and `-Purge`. Then *Delete* > *Forget agent?* or `DELETE /api/v1/agents/<id>`, only while the agent is
   offline (412 otherwise). An agent that connects again is registered again.

## Verify

`GET /api/v1/agents?q=<hostname>`: online, the expected fleet, `configSync` `in_sync`. On Linux `systemctl status
otelcol-supervisor`. Unassigned hosts: *Unassigned* or `GET /api/v1/agents?unassigned=true`.

## Recover

- The installer ends with `ERROR [<code>]`. `plan_rejected` carries the reason of the server: `no_target_version` (the fleet
  has no target version or is on hold: set one in Git or choose one in the UI), `rollout_blocking` (a version rollout of the
  fleet is paused, failed or rolling back: [operate-rollouts.md](operate-rollouts.md)), `unauthorized` (the token is unknown,
  revoked or expired: a new token). The other reasons are on the troubleshooting page.
- A leaked token: revoke it at once; its hosts stay offline until each gets a new token and is re-enrolled (or moved by
  `opamp.autoRebindOnTokenRotation`).

## Pages

- https://myriarch.dev/docs/tasks/connect-a-host/#the-quick-way-the-dialog-add-host
- https://myriarch.dev/docs/tasks/connect-a-host/#6-check-the-result
- https://myriarch.dev/docs/tasks/connect-a-host/#when-the-installer-stops
- https://myriarch.dev/docs/tasks/connect-a-host/#golden-images-and-cloned-machines
- https://myriarch.dev/docs/tasks/connect-a-host/#remove-a-host
- https://myriarch.dev/docs/concepts/fleets/#selectors
- https://myriarch.dev/docs/concepts/fleets/#assignment-and-priority
- https://myriarch.dev/docs/concepts/fleets/#when-does-the-offered-configuration-change
- https://myriarch.dev/docs/concepts/agents/#the-site-attribute-contract
- https://myriarch.dev/docs/concepts/agents/#server-labels
- https://myriarch.dev/docs/operations/authentication/#6-declarative-enrollment-tokens
- https://myriarch.dev/docs/operations/troubleshooting/#installing-a-host-from-the-server
- https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment
