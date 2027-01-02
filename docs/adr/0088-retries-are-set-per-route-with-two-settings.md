# ADR-0088: Retries are set per route with two settings

- Status: Accepted, amended by [ADR-0143](0143-a-zero-duration-in-the-gate-config-is-written-0s.md) (a zero delay is written `0s`), and by [ADR-0305](0305-a-retry-goes-to-another-instance-at-once.md) (a retry at another instance doesn't wait)
- Date: 2026-12-06
- Component: gateway
- Related: [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md), [ADR-0087](0087-retry-get-and-head-on-refused-connections-only.md)

## Decision

Each route has two settings for retries. `proxy_retry_attempts` is the number of retries after the first attempt, and `proxy_retry_base_delay` is the delay before the first retry. The delay doubles after each failed attempt, and the wait is a random time between zero and that delay. A route that omits a setting, or sets it to `0`, gets 2 retries and 100 ms. A negative value fails at startup. There is no maximum delay setting.

## Alternatives rejected

A global setting for all routes.

A setting for the maximum delay.

## Notes

Because `0` means the default, a route cannot switch retries off. The compose file uses 2 retries and 50 ms for the demo.
