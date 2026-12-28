# ADR-0159: The health demo also checks the tailer's output

- Status: Accepted
- Date: 2026-12-28
- Component: process
- Related: [ADR-0120](0120-a-demo-script-is-tested-by-running-it-against-the-stack.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md)

## Decision

`examples/compose/health-demo.sh` also checks the tailer. After it stops `orders`, the tailer's output has to show both the checker's failed result for `orders` and the gate's `route is unhealthy` line for it, or the script fails.

## Rationale

The run of all three programs together can be repeated. The script already stops and starts `orders` and waits for the gate to react.

## Alternatives rejected

- One run by hand with its result noted on the issue, because nothing is kept to run again.
- A separate script, because it would repeat the setup, the token exchange and the cleanup.
- A run in CI, because starting the whole stack makes every pull request slower and can fail for unrelated reasons.
