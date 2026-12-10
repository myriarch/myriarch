# 0056. Compatibility and deprecation rules

- Status: Accepted
- Date: 2026-12-09
- Related: [ADR-0021](0021-publication-gates-and-v0-1-0-scope.md), [ADR-0036](0036-database-schema-compatibility-and-rollback.md), [ADR-0048](0048-release-scope-of-v0-3-0-to-v0-6-0.md), [ADR-0054](0054-fixes-ship-in-the-next-release-from-main.md)

## Context

The condition "stable interfaces" for beta in the [roadmap](../../ROADMAP.md#from-alpha-to-beta) needs written rules, and there are none. Users upgrade the server before their hosts, so the rules must also say which updater versions a server supports. The changelog has no sections for a deprecation or a removal, so a user cannot see ahead what will go.

## Decision

The support page holds the normative rules: [Compatibility and deprecation](../operations/tested-platforms.md#compatibility-and-deprecation). This record names them in short and does not repeat the table.

- A patch release is never incompatible, except for a security fix that its notes name. A minor release breaks only with upgrade notes and, from beta on, with a "Deprecated" entry one minor release ahead.
- GitOps `apiVersion`s overlap for at least two minor releases. A new check of the GitOps format or of the chart is a warning for one minor release before it fails; in 0.x a check that protects a security control may fail at once if the upgrade notes name it.
- "Server N supports updater N and N-1" means: the updater of every patch release of the previous minor release performs version updates with server N, on hosts and in container mode. A host that is installed or re-run from server N gets updater N, because the server serves the installer bundles of its own release only. A patch release never breaks this pairing.
- The sections of a changelog entry are, in this order, "Upgrade notes", "Added", "Changed", "Deprecated", "Removed", "Fixed" and "Security". The release notes of a long section keep "Upgrade notes", "Deprecated", "Removed" and "Security".
- The first entries: `myriarch.dev/v1beta1` is a pure rename of `myriarch.dev/v1alpha1` in v0.6.0, and `v1alpha1` stays accepted for at least two minor releases; the manifests in `contrib/legacy-kubernetes-collector` are removed in v0.6.0.

## Consequences

### Positive

- Users can read what a release may change and what they must do before an upgrade.
- A field change of the GitOps format needs its own announcement, so the rename to `v1beta1` is a search and replace.

### Negative

- Each removal or rename waits one minor release from beta on, which slows clean-ups.
- A check that fails at once in 0.x is an exception that the upgrade notes must name.

## Alternatives considered

- **Put the rules in this record only**: not chosen. The support page is where users look, and its table can grow when an interface gets a rule.
- **Change fields together with the rename to `v1beta1`**: not chosen. A field change needs its own deprecation window; a pure rename is done with search and replace.
