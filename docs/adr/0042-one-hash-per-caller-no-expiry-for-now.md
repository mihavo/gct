# ADR-0042: One hash per caller, no expiry for now

- Status: Superseded by [ADR-0049](0049-idle-callers-expire-after-a-full-refill.md) (idle callers now expire)
- Date: 2026-10-31
- Component: limiter
- Related: [ADR-0039](0039-token-bucket-with-whole-interval-refill.md), [ADR-0041](0041-watch-multi-exec-from-go-instead-of-a-lua-script.md), [ADR-0047](0047-the-retry-loop-gives-up-only-on-a-transaction-conflict.md), [ADR-0048](0048-the-limiter-reads-the-clock-from-redis.md)

## Decision

Key `limiter:<caller>` with fields `tokens` and `last_successful`, and `Watch` on that key alone. The `PEXPIRE` of `ceil(bucket/tokens)*per` was added and then removed at Michael's request, so entries stay forever.

## Rationale

`WATCH` covers whole keys, so two shared hashes made every caller conflict with every other, and a TTL cannot be set on a hash field.

## Alternatives rejected

Two shared hashes with the caller as the field.
