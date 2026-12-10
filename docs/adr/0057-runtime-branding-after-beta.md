# 0057. Runtime branding after beta

- Status: Accepted
- Date: 2026-12-09
- Related: [ADR-0022](0022-white-label-and-neutral-examples.md), [ADR-0048](0048-release-scope-of-v0-3-0-to-v0-6-0.md)

## Context

[ADR-0048](0048-release-scope-of-v0-3-0-to-v0-6-0.md) puts runtime branding into v0.6.0 (decision point 4): product name, logo, favicon, primary color and an environment banner, set through configuration. No user has asked for it. v0.6.0 prepares the beta, and its scope is already the GitOps format `myriarch.dev/v1beta1`, the removal of the legacy collector files and the check of the beta conditions.

## Decision

Runtime branding moves from v0.6.0 to "Later" in the [roadmap](../../ROADMAP.md#later). It stays a wanted feature with its own control audit when it is built.

This supersedes the bullet "Runtime branding as in ADR-0022" of v0.6.0 in [ADR-0048](0048-release-scope-of-v0-3-0-to-v0-6-0.md) and the consequence "Branding arrives with v0.6.0". The rest of ADR-0048 stays. [ADR-0022](0022-white-label-and-neutral-examples.md) (white label and neutral examples) stays as it is.

## Consequences

### Positive

- v0.6.0 only prepares the beta, so its scope is smaller and its checks are easier to finish.
- Branding is built when a user asks for it, with a control audit of the served assets and the content security policy.

### Negative

- An organization that wants its own name and logo in the web UI has to wait.

## Alternatives considered

- **Keep runtime branding in v0.6.0**: not chosen. No user has asked for it, and it competes with the work for the beta.
- **Edit ADR-0048**: not chosen. An accepted record changes only through a new one.
