# ADR-0034: The compose demo timeout is 10 s

- Status: Accepted
- Date: 2026-10-24
- Component: checker, infra
- Related: [ADR-0007](0007-no-dummy-backends-in-go-code.md), [ADR-0023](0023-one-dockerfile-for-all-three-programs.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0029](0029-the-compose-checker-targets-the-services-directly.md)
- Amends: [ADR-0028](0028-the-compose-demo-is-a-small-stress-test.md)

## Decision

`examples/compose/checker.yml` uses `timeout: 10s`, committed in `b7caf2a`.

## Rationale

A target with `?wait=5s` stays `PENDING` for 5 s and then turns `OK`. With `1s` it would turn `TIMEOUT` after 1 s.
