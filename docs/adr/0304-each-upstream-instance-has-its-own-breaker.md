# ADR-0304: Each upstream instance has its own breaker

- Status: Accepted, amended by [ADR-0310](0310-one-request-counts-at-most-once-for-an-instances-breaker.md) (a request counts at most once, not every attempt)
- Date: 2027-01-02
- Component: gateway
- Related: [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md), [ADR-0095](0095-the-breaker-counts-transport-errors-and-503-as-failures.md), [ADR-0097](0097-the-breaker-is-set-per-route-with-a-default.md), [ADR-0303](0303-a-route-has-one-location-or-a-list-of-named-instances.md)

## Decision

Every instance of a route has its own breaker, with its own count of failures, open time and breaker probe. The threshold and the open duration stay settings of the route and apply to each of its instances.

## Rationale

A broken instance is taken out alone, and the others keep working.

## Alternatives rejected

- One breaker per route. It opens after failures in a row, so the successes of a healthy instance keep resetting the count of a broken one. When it does open, it blocks the healthy instances too.
- A breaker per instance and one for the route. There are two sets of settings and states to explain, and a route whose instance breakers are all open turns requests away anyway.

## Notes

The breaker has to count every attempt at its instance, also those that a retry follows. `GET /routes` and the Gate page show one breaker per route today.
