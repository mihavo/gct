# ADR-0143: A zero duration in the gate config is written `0s`

- Status: Accepted
- Date: 2026-12-26
- Component: gateway
- Related: [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md), [ADR-0088](0088-retries-are-set-per-route-with-two-settings.md), [ADR-0111](0111-a-zero-breaker-setting-means-the-default-and-a-negative-one-fails-startup.md)
- Amends: [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md), [ADR-0088](0088-retries-are-set-per-route-with-two-settings.md), [ADR-0111](0111-a-zero-breaker-setting-means-the-default-and-a-negative-one-fails-startup.md)

## Decision

A duration setting that is zero is written `0s` and means the default. A bare `0` stops the gate at startup. For settings that are whole numbers, such as `proxy_retry_attempts`, `0` still means the default.

## Rationale

Every duration needs a unit, and a missing one is always an error that names the line.

## Alternatives rejected

Accepting a bare `0` for durations, which needs a custom decoder in `internal/config`, and all four programs use that package.

## Notes

The config loader has always worked this way, so no code changes. The amended records said that `0` works for every setting.
