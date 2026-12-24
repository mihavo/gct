# ADR-0134: A returning health target logs its health again

- Status: Accepted
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0127](0127-a-route-finds-its-health-target-by-name.md)

## Decision

When a route's target was missing from the checker's answer and comes back, the gate logs one line with the route's current health, at Warn if it is unhealthy and at Info if it is healthy, even when that is the same health as before it went missing.

## Rationale

The last log line for a route always matches what the gate is doing with its requests.

## Alternatives rejected

Logging only when the health differs from the last one the checker reported for the route, because after a return the last line can say there is no health while the gate is rejecting requests.
