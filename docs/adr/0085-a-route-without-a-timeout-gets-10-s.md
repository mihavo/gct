# ADR-0085: A route without a timeout gets 10 s

- Status: Accepted
- Date: 2026-12-06
- Component: gateway
- Related: [ADR-0084](0084-each-route-has-its-own-transport-with-a-header-timeout.md)

## Decision

A route that leaves out `proxy_upstream_timeout` gets a response header timeout of 10 seconds. A value of `0` in the config means the same as an omitted field.

## Rationale

No reason was stated for the value of 10 seconds. The first version in the code used 10 minutes, and Michael replaced it with 10 seconds. A route that needs longer sets its own value.

## Alternatives rejected

A default of 10 minutes. It was the first value written, and no reason for it was stated.

Failing at startup when the field is missing. No reason was stated for preferring a fallback.
