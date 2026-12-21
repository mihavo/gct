# ADR-0099: An adversarial test agent follows each implementation task

- Status: Accepted, amended by [ADR-0120](0120-a-demo-script-is-tested-by-running-it-against-the-stack.md) (a demo script is tested by running it, with no committed test)
- Date: 2026-12-19
- Component: process
- Amends: [ADR-0093](0093-only-dependent-work-waits-for-review.md)
- Related: [ADR-0091](0091-agents-implement-the-tasks-and-every-change-is-reviewed.md), [ADR-0092](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md)

## Decision

As soon as an agent finishes implementing a task, a different agent writes its tests, runs them and commits them, without waiting for the review. The test agent works adversarially: it reads the new code as well as the invariants and tries to find every way the code could be wrong.

## Alternatives rejected

A test task that waits until the code's pull request is accepted.

## Notes

The tests go on the implementation's branch and pull request, as their own commit, so the review starts from tested code. ADR-0092 already lets small related tasks share one pull request.

A test that fails because the code is wrong is reported together with the failing case and is never weakened to pass. The code is fixed on the same branch, and the test is committed once it passes.
