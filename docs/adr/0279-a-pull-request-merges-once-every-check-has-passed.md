# ADR-0279: A pull request merges once every check has passed

- Status: Accepted
- Date: 2026-12-30
- Component: process
- Amends: [ADR-0092](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md)
- Related: [ADR-0091](0091-agents-implement-the-tasks-and-every-change-is-reviewed.md), [ADR-0099](0099-an-adversarial-test-agent-follows-each-implementation-task.md)

## Decision

A pull request is squash-merged without a separate acceptance once all of its checks are done: the code has been read, the adversarial tests are in, CodeRabbit has reviewed the last commit and its valid findings are fixed, no design question is open, and the required GitHub checks pass on the last commit. A change that gets a deep review (ADR-0091) merges after that review.

## Alternatives rejected

- Asking before every merge.
