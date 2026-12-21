# ADR-0120: A demo script is tested by running it against the stack

- Status: Accepted
- Date: 2026-12-21
- Component: process
- Amends: [ADR-0099](0099-an-adversarial-test-agent-follows-each-implementation-task.md)
- Related: [ADR-0092](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md)

## Decision

For a demo script under `examples/`, the test agent tests it by running it against the compose stack, adversarially and by hand, and commits no test. The scenarios it ran and their results are recorded in the pull request's description.

## Alternatives rejected

A shellcheck step for the scripts in CI. A committed harness that runs the demo against the stack with interrupts.

## Notes

The rest of ADR-0099 still applies: a different agent tests the script as soon as it is written, a bug it finds is reported with a reproduction and fixed on the same branch, and nothing is weakened to pass.
