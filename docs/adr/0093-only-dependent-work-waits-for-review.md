# ADR-0093: Only dependent work waits for review

- Status: Accepted, amended by [ADR-0099](0099-an-adversarial-test-agent-follows-each-implementation-task.md) (tests no longer wait for the code's review)
- Date: 2026-12-17
- Component: process
- Related: [ADR-0091](0091-agents-implement-the-tasks-and-every-change-is-reviewed.md), [ADR-0092](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md)

## Decision

A task that builds on a pull request not yet accepted waits for that review. Tasks that do not depend on it carry on while reviews are pending.

## Rationale

Pending reviews should not stall tasks that do not depend on them.

## Alternatives rejected

Starting no new work while reviews are pending.
