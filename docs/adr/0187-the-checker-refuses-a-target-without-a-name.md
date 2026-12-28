# ADR-0187: The checker refuses a target without a name

- Status: Accepted
- Date: 2026-12-29
- Component: checker
- Related: [ADR-0036](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md), [ADR-0142](0142-the-gate-refuses-duplicate-and-empty-route-names.md)

## Decision

The checker's startup fails when a target has no name, as it already does for two targets with the same name.

## Rationale

The name is how the table, the answers of the endpoints, the gate and the dashboard identify a target. Without one, the dashboard shows a row that nobody can assign to a service, and no route can use that target's health.

## Alternatives rejected

- Accepting it and showing the URL instead. `GET /targets` never gives a URL away.
