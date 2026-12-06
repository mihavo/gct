# ADR-0049: Idle callers expire after a full refill

- Status: Accepted
- Date: 2026-11-01
- Component: limiter
- Related: [ADR-0039](0039-token-bucket-with-whole-interval-refill.md), [ADR-0041](0041-watch-multi-exec-from-go-instead-of-a-lua-script.md), [ADR-0047](0047-the-retry-loop-gives-up-only-on-a-transaction-conflict.md), [ADR-0048](0048-the-limiter-reads-the-clock-from-redis.md)
- Amends: [ADR-0042](0042-one-hash-per-caller-no-expiry-for-now.md)

## Decision

The key's TTL is `ceil(bucket/tokens) * per`, set with `PEXPIRE` in the same pipeline as `HSET`, only on allowed requests. A missing key means a full bucket.

## Rationale

Once a bucket would be full again the stored state says nothing the default does not, so the hash can go. Denied requests write nothing, so they cannot extend it.

## Alternatives rejected

No expiry, which leaves one hash per caller forever.
