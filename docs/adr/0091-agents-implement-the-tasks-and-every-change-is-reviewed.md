# ADR-0091: Agents implement the tasks and every change is reviewed

- Status: Accepted
- Date: 2026-12-17
- Component: process
- Related: [ADR-0092](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md), [ADR-0093](0093-only-dependent-work-waits-for-review.md)

## Decision

From ENG-34 on, the work is split into small Linear tasks that agents implement, tests included. Design decisions and invariants are settled before a task starts, every change is reviewed before it merges, and code is edited by hand only when necessary.

## Alternatives rejected

Writing the code by hand, with guidance only.

Writing each feature's core by hand and leaving the rest to agents.

## Notes

Code that shares state, starts a goroutine or moves between states gets a deep review.
