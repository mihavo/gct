# ADR-0139: The health answer names each target's state

- Status: Accepted
- Date: 2026-12-24
- Component: checker, gateway
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0127](0127-a-route-finds-its-health-target-by-name.md), [ADR-0132](0132-a-health-answer-without-targets-is-a-failed-poll.md), [ADR-0138](0138-a-targets-health-is-unknown-until-probes-settle-it.md)
- Amends: [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md)

## Decision

Each target in the answer of `GET /health` has its name and a `health` field that is `"healthy"`, `"unhealthy"` or `"unknown"`. Every configured target is listed, also while its health is unknown.

## Rationale

A named state is hard to misread.

## Alternatives rejected

- A `healthy` boolean that is `null` when unknown, because Go decodes `null` into a plain `bool` as `false`, so a reader can take an unknown target as unhealthy and block its route.
- Leaving unknown targets out, because the list is empty right after startup, which the gate treats as a failed poll, and the gate would warn that a route has no target.
