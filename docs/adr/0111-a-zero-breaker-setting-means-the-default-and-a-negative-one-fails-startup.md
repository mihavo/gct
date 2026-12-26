# ADR-0111: A zero breaker setting means the default, and a negative one fails startup

- Status: Accepted, amended by [ADR-0143](0143-a-zero-duration-in-the-gate-config-is-written-0s.md) (a zero open duration is written `0s`)
- Date: 2026-12-20
- Component: gateway
- Related: [ADR-0097](0097-the-breaker-is-set-per-route-with-a-default.md), [ADR-0098](0098-the-breaker-defaults-to-5-failures-and-30-s-open.md), [ADR-0110](0110-the-breaker-settings-are-named-proxy-breaker.md)

## Decision

A route that leaves out `proxy_breaker_failure_threshold` or `proxy_breaker_open_duration`, or sets it to `0`, gets the default: 5 failures or 30 s. A negative value stops the gate at startup with an error naming the route and the setting. Every route has a breaker, and no setting turns it off.

## Rationale

It is the same rule the timeout and retry settings follow, so a route's settings all read one way.

## Alternatives rejected

A threshold of `0` turning the route's breaker off, which makes `0` mean different things for the two settings. A separate `proxy_breaker_disabled` setting, which nobody has needed yet.

## Notes

`newBreaker` already rejects a threshold or duration that isn't positive, so the config layer must replace `0` with the default before it builds the breaker.
