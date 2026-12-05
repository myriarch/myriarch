# 0053. The agent skill is Apache-2.0

- Status: Accepted
- Date: 2026-12-05
- Related: [ADR-0018](0018-license-and-copyright.md), [ADR-0030](0030-reuse-compliance-and-third-party-notices.md)

## Context

The agent skill under `plugins/` consists of Markdown files that users install and copy into their own tools. `REUSE.toml` declares `plugins/**` as Apache-2.0, and the skill and the marketplace file say so. Item 3 of [ADR-0030](0030-reuse-compliance-and-third-party-notices.md), `CONTRIBUTING.md` and `README.md` put every Markdown file under CC-BY-4.0 and list only `gitops-template/` and two root documents as exceptions, so the license that a contributor to the skill is told about differs from the declared one.

## Decision

We will license the agent skill under `plugins/` as Apache-2.0, like the GitOps template, so that the files that users copy carry a single license. This amends item 3 of ADR-0030. `CONTRIBUTING.md` and `README.md` name the skill among the Apache-2.0 exceptions.

## Consequences

### Positive

- The license of a contribution to the skill is the license that the files declare.

### Negative

- One more exception to the rule that Markdown files are CC-BY-4.0.

## Alternatives considered

- **CC-BY-4.0 for the skill**: the declared license, `SKILL.md` and the marketplace file would change, and users would copy content under a documentation license into their tools.
