# ADR-0141: A change updates its docs page in the same pull request

- Status: Accepted, amended by [ADR-0144](0144-a-new-feature-adds-its-documentation-in-the-same-pull-request.md) (a new feature also adds its documentation)
- Date: 2026-12-25
- Component: process
- Related: [ADR-0092](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md), [ADR-0099](0099-an-adversarial-test-agent-follows-each-implementation-task.md)

## Decision

A pull request that changes a setting or a behavior also updates the pages of the documentation site in `docs/` that describe it. The site describes only what works on `main`.

## Rationale

The detailed pages would otherwise be the first to go wrong. Planned features go stale and make readers doubt the rest.
