# ADR-0122: The gate polls the checker for upstream health over HTTP

- Status: Accepted
- Date: 2026-12-22
- Component: gateway, checker
- Related: [ADR-0029](0029-the-compose-checker-targets-the-services-directly.md), [ADR-0033](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md)

## Decision

The checker serves its latest results on an HTTP endpoint, and the gate polls that endpoint in the background. The gate does not import the checker, and no client request waits on a call to it.

## Rationale

The three programs stay separate, one checker can serve several gates, and a crash in the checker cannot stop the gate.

## Alternatives rejected

The gate importing the checker as a library and running its workers in process. Every gate instance would probe every service, a panic in a checker goroutine would stop the gate, and the separate checker program would no longer be what feeds the gate.

## Notes

The gate needs a rule for when the checker is unreachable or its last answer is old. Only the gatherer goroutine reads the results today, so the endpoint needs a safe way to read them.
