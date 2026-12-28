# ADR-0199: The Gate page says when the checker has no target for a route

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, dashboard
- Related: [ADR-0127](0127-a-route-finds-its-health-target-by-name.md), [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md), [ADR-0198](0198-the-gate-page-tells-a-gate-without-a-checker-from-one-that-lost-it.md)

## Decision

When the checker's fresh answer has no target with a route's name, the gate's status says so, and the Gate page shows "no target" for the route's health instead of "unknown". "Show in Checker" is disabled for that route.

## Rationale

A wrong name shows at once. Today the only hint is one warning in the gate's log.

## Alternatives rejected

- "unknown" with a button that works, where the Checker page then says that it has no such target. The reason shows only after a click.
- "unknown" with a button that leads to the first target, which is not the one that was asked for.

## Notes

The gate still forwards the requests of such a route, as [ADR-0127](0127-a-route-finds-its-health-target-by-name.md) says. A link that names a target the checker doesn't have, such as an old bookmark, opens the Checker page with the first target selected.
