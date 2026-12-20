# ADR-0097: The breaker is set per route with a default

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md), [ADR-0088](0088-retries-are-set-per-route-with-two-settings.md), [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md)

## Decision

Each route sets its own breaker threshold and open duration. A route that leaves a setting out gets a default value that is the same for every route, as with the timeout and retry settings.

## Rationale

It matches how the timeout and retry settings already work, and it lets a flaky upstream get looser settings than a stable one.

## Alternatives rejected

One threshold and one open duration for the whole gate.

## Notes

The default values, the setting names, and what `0` or a negative value means are not decided yet.

Tracked in ENG-34.
