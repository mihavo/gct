# ADR-0041: `WATCH`/`MULTI`/`EXEC` from Go instead of a Lua script

- Status: Accepted
- Date: 2026-10-30
- Component: limiter
- Related: [ADR-0039](0039-token-bucket-with-whole-interval-refill.md), [ADR-0042](0042-one-hash-per-caller-no-expiry-for-now.md), [ADR-0047](0047-the-retry-loop-gives-up-only-on-a-transaction-conflict.md), [ADR-0048](0048-the-limiter-reads-the-clock-from-redis.md), [ADR-0049](0049-idle-callers-expire-after-a-full-refill.md)

## Decision

Michael chose a Go function (reason not stated beyond that; the arithmetic stays in Go). Claude named the costs: more round trips, retries on a hot key (32 goroutines on one key left about 940 of 3200 requests at the retry cap), and a Redis clock needs `tx.Time`.

## Alternatives rejected

A script (one round trip, no conflicts), a distributed lock, a fixed window with `INCR`.
