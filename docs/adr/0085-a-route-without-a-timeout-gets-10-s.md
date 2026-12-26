# ADR-0085: A route without a timeout gets 10 s

- Status: Accepted, amended by [ADR-0143](0143-a-zero-duration-in-the-gate-config-is-written-0s.md) (a zero timeout is written `0s`)
- Date: 2026-12-06
- Component: gateway
- Related: [ADR-0084](0084-each-route-has-its-own-transport-with-a-header-timeout.md)

## Decision

A route that leaves out `proxy_upstream_timeout` gets a response header timeout of 10 seconds. A value of `0` in the config means the same as an omitted field.

## Rationale

A route that needs longer sets its own value.

## Alternatives rejected

A default of 10 minutes, the first value written.

Failing at startup when the field is missing.
