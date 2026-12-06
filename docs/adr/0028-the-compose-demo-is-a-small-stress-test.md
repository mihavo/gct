# ADR-0028: The compose demo is a small stress test

- Status: Accepted, amended by [ADR-0029](0029-the-compose-checker-targets-the-services-directly.md) (targets now call the services directly); [ADR-0034](0034-the-compose-demo-timeout-is-10-s.md) (the timeout is now 10 s)
- Date: 2026-10-22
- Component: checker, infra
- Related: [ADR-0007](0007-no-dummy-backends-in-go-code.md), [ADR-0023](0023-one-dockerfile-for-all-three-programs.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md)

## Decision

Eight `traefik/whoami` upstreams, eight gate routes, eight checker targets, `interval: 500ms`, `timeout: 1s`, `workers: 4`. The targets first went through the gate and were changed the same day to hit the services directly (see the next entry).

## Rationale

Eight targets over four workers takes two waves, so the pool queues instead of running everything at once. 500 ms is fast enough to watch the table redraw live.
