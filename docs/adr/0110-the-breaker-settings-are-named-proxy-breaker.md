# ADR-0110: The breaker settings are named proxy_breaker_*

- Status: Accepted
- Date: 2026-12-20
- Component: gateway
- Related: [ADR-0097](0097-the-breaker-is-set-per-route-with-a-default.md), [ADR-0098](0098-the-breaker-defaults-to-5-failures-and-30-s-open.md)

## Decision

A route sets its breaker with `proxy_breaker_failure_threshold`, a count of failures in a row, and `proxy_breaker_open_duration`, a duration such as `30s`.

## Rationale

The names follow the `proxy_` prefix of `proxy_upstream_timeout`, `proxy_retry_attempts` and `proxy_retry_base_delay`, so every setting about how a route talks to its upstream reads as one group.

## Alternatives rejected

`breaker_failure_threshold` and `breaker_open_duration` without the prefix, which break that pattern. A nested `breaker:` block under the route, which would be the first nested route setting and needs its own struct.
