# ADR-0088: Retries are set per route with two settings

- Status: Accepted
- Date: 2026-12-06
- Component: gateway
- Related: [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md), [ADR-0087](0087-retry-get-and-head-on-refused-connections-only.md)

## Decision

Each route has two settings for retries. `proxy_retry_attempts` is the number of retries after the first attempt, and `proxy_retry_base_delay` is the delay before the first retry. The delay doubles after each failed attempt, and the wait is a random time between zero and that delay. A route that omits a setting, or sets it to `0`, gets 2 retries and 100 ms. A negative value fails at startup. There is no maximum delay setting.

## Rationale

No reason was stated. Michael accepted the names and the defaults when they were proposed.

## Alternatives rejected

A global setting for all routes. No reason was stated.

A setting for the maximum delay. No reason was stated.

## Notes

Because `0` means the default, a route cannot switch retries off. The compose file uses 2 retries and 50 ms for the demo.
