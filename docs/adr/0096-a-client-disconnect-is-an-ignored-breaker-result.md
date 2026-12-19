# ADR-0096: A client disconnect is an ignored breaker result

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md), [ADR-0090](0090-the-breaker-ignores-results-from-before-its-last-state-change.md), [ADR-0095](0095-the-breaker-counts-transport-errors-and-503-as-failures.md)

## Decision

A request whose client left before the upstream answered reports an ignored result to the breaker, a third value next to success and failure. In closed, an ignored result leaves the state and the failure count unchanged. In half-open, it frees the probe slot without a state change, so the next request is let through as the probe.

## Rationale

A client that gives up says nothing about the upstream's health, so counting it as a failure would let impatient clients open the breaker on a healthy upstream. The request still has to report something, or a probe whose client left would hold the half-open breaker and reject every request.

## Alternatives rejected

Counting a client disconnect as a failure, which keeps the result to success or failure.

## Notes

The transport returns `context.Canceled` in this case, either from the inner transport or from the retry wait. A response header timeout is not a disconnect and stays a failure under ADR-0095.

ADR-0090 still applies first: an ignored result from a request let through before the last state change does nothing, the probe slot included.

Tracked in ENG-34.
