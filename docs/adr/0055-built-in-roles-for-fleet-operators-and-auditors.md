# 0055. Built-in roles for fleet operators and auditors

- Status: Accepted
- Date: 2026-12-09
- Related: [ADR-0048](0048-release-scope-of-v0-3-0-to-v0-6-0.md), [ADR-0025](0025-login-without-enterprise-idp.md)

## Context

Until now Myriarch had three roles: `viewer`, `operator` and `admin`. The `operator` role holds every operational permission. A team that only chooses collector versions and watches rollouts therefore also gets the server-wide actions: triggering a GitOps sync, managing the artifact cache, sending test notifications and forgetting agents. An audit reader needs the audit log, which only `operator` and `admin` could read, and with it every operational action.

[ADR-0048](0048-release-scope-of-v0-3-0-to-v0-6-0.md) names "A role for fleet operators" in the scope of v0.5.0. Git stays the source of truth, and the UI chooses within the frame that Git defines; the role decides who may choose. The permissions of the server are already fine-grained (`audit:read`, `fleets:set_version`, `rollouts:operate`, `agents:operate`, `releases:acknowledge` and others), so the question is how to group them.

## Decision

1. We add two built-in roles, `auditor` and `fleet_operator`. The roles form a chain, and each role includes the one before it: `viewer` < `auditor` < `fleet_operator` < `operator` < `admin`.
2. The permission sets are:
   - `auditor`: `viewer` plus `audit:read`;
   - `fleet_operator`: `auditor` plus `fleets:set_version`, `rollouts:operate`, `agents:operate` (restart and resync) and `releases:acknowledge` (acknowledge and refresh);
   - `operator`: `fleet_operator` plus `agents:delete`, `gitops:sync`, `artifacts:manage` and `notifications:test`;
   - `admin` is unchanged: `operator` plus `tokens:manage`, `enrollment:manage` and `users:manage`.
3. `gitops:sync` and `artifacts:manage` stay with `operator`. The leader prefetches the artifacts of the target versions of fleets with the updater executor every 10 minutes, so the prefetch step of a version update is optional, and a fleet operator does not need it.
4. We add no permission strings and no fleet-scoped grants. An unknown role still gets no permissions.
5. The roles are available in the role mapping of the identity provider (`auth.oidc.roleMapping.auditor` and `.fleetOperator`, also below `users`) and as `defaultRole`. A user who matches several mappings gets the highest role.
6. Rolling update: a replica of an earlier version gives a role that it does not know no permissions, so it fails closed, and it refuses a configuration with the new keys. Assign the new roles and add the new keys only after every replica runs the new version. The database migration only widens the role checks.

A test sends a request for every operation of the API contract with every role and checks that the answer is `403` exactly when the role lacks the permission of the route.

## Consequences

### Positive

- Fleet teams choose versions and operate rollouts without server-wide actions, and audit readers read the log without operating anything.
- The chain keeps the rule that a higher role never has less than a lower one. The permission strings, the API contract (`x-permission`) and the agent protocol do not change.
- A role that an older replica does not know has no access there, which is the safe direction.

### Negative

- A fleet operator cannot trigger a GitOps sync, so a change that should apply at once waits for the next poll or for an operator.
- A fleet operator cannot prefetch an artifact. The leader does it within 10 minutes, so a version update may wait for that.
- The role applies to every fleet. A team that owns one fleet gets the right for all of them until fleet scopes exist.
- During a rolling update an administrator has to keep the order (upgrade, then configuration, then assignment).

## Alternatives considered

- **Fleet-scoped grants now**: they need a grant model (who grants what on which fleet, how a grant is stored and audited) and a change of every permission check. That is a larger change than the beta needs. The chain does not prevent it later.
- **New permission strings**: the existing strings already separate the actions, so the roles only group them. New strings would change the contract and the older replicas during a rolling update.
- **An auditor outside the chain**: a role that reads the audit log without reading the rest would break the rule that each role includes the one before it, and every check would need a second rule.
- **Giving `fleet_operator` the GitOps sync and the prefetch**: both act on the server as a whole, not on a fleet. The prefetch is optional because the leader does it, and a sync is the operator's decision about the repository.
