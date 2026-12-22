# ADR-0128: A checker that feeds a gate probes the services directly

- Status: Accepted
- Date: 2026-12-22
- Component: checker
- Related: [ADR-0029](0029-the-compose-checker-targets-the-services-directly.md), [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md), [ADR-0126](0126-a-target-is-unhealthy-after-two-failed-probes-in-a-row.md)

## Decision

A checker whose results feed a gate never probes through that gate. The targets in `configs/checker.yml` use the same locations as the routes in `configs/gate.yml`.

## Rationale

A probe through the gate gets 401 because it has no token. Even with a token, once a target is unhealthy the gate answers the probe with its own 503, so the target never becomes healthy again.

## Alternatives rejected

Probing through the gate with a token, and skipping the health check for the checker's client. It needs token fetching in the checker and a special case in the gate, and a problem in the gate makes every service look unhealthy.

## Notes

Nothing checks the path through the gate itself. This settles GCT-77.
