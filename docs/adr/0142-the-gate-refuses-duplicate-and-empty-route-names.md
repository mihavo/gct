# ADR-0142: The gate refuses duplicate and empty route names

- Status: Accepted
- Date: 2026-12-26
- Component: gateway
- Related: [ADR-0036](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md), [ADR-0127](0127-a-route-finds-its-health-target-by-name.md)

## Decision

Startup fails when two routes have the same name or a route has no name, as it does for a duplicate prefix.

## Rationale

Every log line about a route then points at one route.

## Alternatives rejected

- Allowing both, because a copied name makes two routes share one target's health and can block a working route, and the log can't tell the two apart.
- Refusing only empty names, which keeps that problem for two routes with the same name.

## Notes

Two prefixes for the same upstream need two route names, so the checker needs two targets with the same URL to give both routes health.
