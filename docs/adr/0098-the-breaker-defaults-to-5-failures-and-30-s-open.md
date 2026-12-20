# ADR-0098: The breaker defaults to 5 failures and 30 s open

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md), [ADR-0097](0097-the-breaker-is-set-per-route-with-a-default.md)

## Decision

A route that leaves out the breaker threshold gets 5 failures in a row, and a route that leaves out the open duration gets 30 seconds.

## Rationale

Five failed requests in a row are reached quickly when the upstream is down, while one or two errors on a healthy upstream do not trip the breaker. Thirty seconds keeps traffic off a dead upstream and still sends a probe twice a minute.

## Alternatives rejected

3 failures and 10 seconds. It trips sooner and probes more often, but a short burst of errors on a healthy upstream can open it.

10 failures and 60 seconds. More requests reach a dead upstream before it trips, and a recovered upstream waits up to a minute for traffic.

## Notes

The setting names, and what `0` or a negative value means, are not decided yet.

Tracked in ENG-34.
