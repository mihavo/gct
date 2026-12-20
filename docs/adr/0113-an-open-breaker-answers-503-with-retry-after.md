# ADR-0113: An open breaker answers 503 with Retry-After from the route's open duration

- Status: Accepted
- Date: 2026-12-20
- Component: gateway
- Related: [ADR-0095](0095-the-breaker-counts-transport-errors-and-503-as-failures.md), [ADR-0097](0097-the-breaker-is-set-per-route-with-a-default.md), [ADR-0111](0111-a-zero-breaker-setting-means-the-default-and-a-negative-one-fails-startup.md)

## Decision

A request the breaker rejects gets `503 Service Unavailable` through `appjson.WriteError`, with a `Retry-After` header set to the route's `proxy_breaker_open_duration` in whole seconds, rounded up. The upstream is not called and the breaker API stays as it is.

## Alternatives rejected

A `Retry-After` with the exact time left until the breaker goes half-open, which needs `Allow` to return that time. A 503 with no `Retry-After`. The 502 the gateway already sends for upstream errors.

## Notes

The header is an upper bound: a request rejected near the end of the open period is told to wait the full duration. `Allow` does not say why it rejected, so a half-open breaker whose probe slot is taken sends the same answer.
