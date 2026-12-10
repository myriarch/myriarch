# Troubleshoot an installation

Use when: "it does not start", "the server is not ready", "Git changes do not arrive", "a sync fails", "an agent does not
appear", "an agent is unassigned", "the installer ended with ERROR", "OIDC sign-in fails", "a rollout waits". Role: `viewer`
for the checks; the fix of a cause may need `operator` or `admin`, or access to the server and the repository.

## First steps

In this order:

1. Read the log of `myriarchd` and `myriarchd version`.
2. `curl localhost:8080/readyz` (adjust the address): `ready`, or 503 `not ready` (the cause is in the log).
3. `GET /api/v1/gitops/status`, and `myrctl validate --strict` on the repository.
4. The page of the agent or rollout in the UI ([find-and-inspect.md](find-and-inspect.md)).
5. The table below, then https://myriarch.dev/docs/operations/troubleshooting/.

## Symptoms

| Symptom | Likely cause | Page section |
|---|---|---|
| `too many open files` | The shell limit is too low | [Local development](https://myriarch.dev/docs/operations/troubleshooting/#local-development) |
| `address already in use` or "refusing to start dev mode" | Port 8080 or 54329 is taken, or the settings look like production | [Local development](https://myriarch.dev/docs/operations/troubleshooting/#local-development) |
| `/readyz` answers 503 | The database or the event bus is not ready | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| GitOps status `error`, or Git changes do not arrive | Validation error, or no sync trigger yet | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| A sync fails with a `reason` such as `auth_failed` or `unknown_ca` (Available from v0.4.0) | Token, access, outbound policy, CA or branch of the Git connection | [GitOps fetch errors](https://myriarch.dev/docs/operations/troubleshooting/#gitops-fetch-errors) |
| `x509: certificate signed by unknown authority` | The server does not know the CA of the target (`outbound.caFile`) | [Server and GitOps](https://myriarch.dev/docs/operations/troubleshooting/#server-and-gitops) |
| The installer ends with `ERROR [<code>]` | The code names the cause | [Installing a host](https://myriarch.dev/docs/operations/troubleshooting/#installing-a-host-from-the-server) |
| An agent does not appear, or the handshake answers 401 | Missing or wrong enrollment token | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| An agent is `unassigned` | No selector matches, or two fleets have the same priority | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| "the instance uid is bound to another credential" | A cloned machine, or a host with another token than at its first registration; an admin releases the binding with `POST /api/v1/agents/{id}/actions/reenroll` | [Agents and assignment](https://myriarch.dev/docs/operations/troubleshooting/#agents-and-assignment) |
| A download answers 503 from a replica that is still warming (Available from v0.5.0) | The replica fetches the file in the background (`artifacts.coldServeWait`); an updater of v0.4.x fails its target: *Retry failed* once the file is there | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| A rollout waits in `waiting_approval`, is `paused` or `failed`, or its targets stay `pending` or in `waiting_window` | The decision table of [operate-rollouts.md](operate-rollouts.md) | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| A configuration target fails with "interrupted by a Supervisor restart" (Available from v0.5.0) | The supervisor restarted twice while it applied the same configuration (the first time is retried automatically), or a replica of v0.4.x got the report; *Retry failed* | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| An agent stays `failed` while its collector runs, after a rolled-back version update, with "Agent exited unexpectedly ... while applying configuration" (Available from v0.5.0) | The collector crashed during the apply; the next `applied` for the same configuration ends the mark: the supervisor reports it within `config_apply_timeout` after its next start (the rollback of the updater restarts it), and an agent that v0.4.x left `failed` after it reported `applied` heals at its next reconnect; otherwise fix the cause, restart the supervisor service or *Resync* | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| A version target fails with `cannot download file ...` after several attempts (Available from v0.5.0) | The server or the mirror did not answer within the updater's retries | [Rollouts](https://myriarch.dev/docs/operations/troubleshooting/#rollouts) |
| OIDC sign-in fails | Issuer mismatch or no role matched | [Sign-in](https://myriarch.dev/docs/operations/troubleshooting/#sign-in) |
| An action answers 403 "permission ... is required" (Available from v0.5.0) | The role lacks the permission; the roles table of SKILL.md names the lowest role that has it | [Sign-in](https://myriarch.dev/docs/operations/troubleshooting/#sign-in) |
