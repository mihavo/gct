# ADR-0127: A route finds its health target by name

- Status: Accepted, amended by [ADR-0303](0303-a-route-has-one-location-or-a-list-of-named-instances.md) (a route with several instances finds the health of each by the instance's name)
- Date: 2026-12-22
- Component: gateway
- Related: [ADR-0036](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md), [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md)

## Decision

The gate uses the health of the checker target whose name equals the route's name. A route with no matching target has unknown health, so the gate forwards its requests and logs a warning about the missing target.

## Rationale

It needs no new setting, the names already match in both config sets, and a probe URL can use any path or host.

## Alternatives rejected

- An optional route key that names the target, which mostly repeats the route's name.
- Comparing the route's location with the target's URL, which breaks when the gate and the checker reach the same service under different hosts, and makes the checker publish its target URLs.

## Notes

Several instances per route (GCT-37, GCT-38) will need more than one name per route.
