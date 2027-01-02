# ADR-0306: A route without a usable instance answers 503 at once

- Status: Accepted
- Date: 2027-01-02
- Component: gateway
- Related: [ADR-0113](0113-an-open-breaker-answers-503-with-retry-after.md), [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md), [ADR-0303](0303-a-route-has-one-location-or-a-list-of-named-instances.md), [ADR-0304](0304-each-upstream-instance-has-its-own-breaker.md)

## Decision

The gate picks only from the instances of a route that aren't unhealthy and whose breaker lets the request through. When there is none, it answers `503 Service Unavailable` with `Retry-After` and calls no instance.

## Rationale

It is the same rule as for a route with one location. Clients get a quick answer, and overloaded instances get room to recover.

## Alternatives rejected

Ignoring the health when every instance is unhealthy, and trying them anyway. A wrong probe setting that marks all of them unhealthy does no harm then. But in a real outage clients wait for timeouts until the breakers open, and a route with one location would behave differently from one with several.

## Notes

An instance with unknown health is used, as in [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md). A wrong probe setting that marks every instance unhealthy blocks a route that works.
