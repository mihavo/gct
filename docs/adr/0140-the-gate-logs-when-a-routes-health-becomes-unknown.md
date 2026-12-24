# ADR-0140: The gate logs when a route's health becomes unknown

- Status: Accepted
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0134](0134-a-returning-health-target-logs-its-health-again.md), [ADR-0138](0138-a-targets-health-is-unknown-until-probes-settle-it.md), [ADR-0139](0139-the-health-answer-names-each-targets-state.md)

## Decision

When a route's target goes from healthy or unhealthy to unknown, the gate logs one line at Info. When its health settles again, the gate logs one line with it, at Warn if it is unhealthy and at Info if it is healthy. A target that is unknown from the gate's start logs nothing for that, and its first health is logged only if it is unhealthy.

## Rationale

After a checker restart, the log shows when the gate started forwarding a route's requests again.

## Alternatives rejected

- Logging the same Warn as for a target the checker doesn't list, because every route would warn each time the gate starts before the checker's first probes finish.
- Logging nothing, because after a checker restart the last line for a route can say unhealthy while the gate forwards its requests.

## Notes

A target that returns as unknown logs a line for that (ADR-0134). Its next health is then logged too, also when it is the first one the gate sees for the route and it is healthy.
