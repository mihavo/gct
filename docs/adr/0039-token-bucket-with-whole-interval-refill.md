# ADR-0039: Token bucket with whole-interval refill

- Status: Accepted
- Date: 2026-10-27
- Component: limiter
- Related: [ADR-0041](0041-watch-multi-exec-from-go-instead-of-a-lua-script.md), [ADR-0042](0042-one-hash-per-caller-no-expiry-for-now.md), [ADR-0047](0047-the-retry-loop-gives-up-only-on-a-transaction-conflict.md), [ADR-0048](0048-the-limiter-reads-the-clock-from-redis.md), [ADR-0049](0049-idle-callers-expire-after-a-full-refill.md), [ADR-0050](0050-no-retry-after-header-on-429.md)

## Decision

Per caller, a token count and the time of the last allowed request. A request adds `intervals * tokens` (capped at the bucket size), where `intervals` is whole intervals since that time. A new caller starts full. Leftover time is lost.

## Rationale

It is the simplest model Michael could reason about, and a client slightly under the rate is sometimes refused (a test pins it).

## Alternatives rejected

Fractional tokens, and a goroutine ticking every interval for every caller.
