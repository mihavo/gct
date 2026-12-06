# ADR-0023: One Dockerfile for all three programs

- Status: Accepted
- Date: 2026-10-22
- Component: infra
- Related: [ADR-0007](0007-no-dummy-backends-in-go-code.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0028](0028-the-compose-demo-is-a-small-stress-test.md), [ADR-0029](0029-the-compose-checker-targets-the-services-directly.md), [ADR-0034](0034-the-compose-demo-timeout-is-10-s.md)

## Decision

`ARG CMD=gate` and `go build -o /out/app ./cmd/${CMD}`. The compose `checker` service passes `args: {CMD: checker}`.

## Rationale

The default keeps the existing `gate` service working with no change to its block.

## Alternatives rejected

A second Dockerfile per program.
