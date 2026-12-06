# ADR-0007: No dummy backends in Go code

- Status: Accepted
- Date: 2026-10-05
- Component: infra
- Related: [ADR-0023](0023-one-dockerfile-for-all-three-programs.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0028](0028-the-compose-demo-is-a-small-stress-test.md), [ADR-0029](0029-the-compose-checker-targets-the-services-directly.md), [ADR-0034](0034-the-compose-demo-timeout-is-10-s.md)

## Decision

Tests use `httptest.NewServer`. The manual demo uses `examples/compose/` with two `traefik/whoami` containers.

## Rationale

The project should stay reusable, and demo pieces should be clearly separate. `examples/compose/` holds the demo-only config (listen on `0.0.0.0`, upstreams by compose service name). The `Dockerfile` at the root is the reusable part.
