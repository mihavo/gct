# ADR-0048: The limiter reads the clock from Redis

- Status: Accepted
- Date: 2026-11-01
- Component: limiter
- Related: [ADR-0039](0039-token-bucket-with-whole-interval-refill.md), [ADR-0041](0041-watch-multi-exec-from-go-instead-of-a-lua-script.md), [ADR-0042](0042-one-hash-per-caller-no-expiry-for-now.md), [ADR-0047](0047-the-retry-loop-gives-up-only-on-a-transaction-conflict.md), [ADR-0049](0049-idle-callers-expire-after-a-full-refill.md)

## Decision

`limit` reads `tx.Time` inside the watch and uses it for refill and for `last_successful`.

## Rationale

Every gateway instance then shares one clock, so clock skew between instances cannot change who gets tokens. Tests set the clock with miniredis `SetTime`.

## Alternatives rejected

The gateway's `time.Now()`.
