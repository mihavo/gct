# ADR-0047: The retry loop gives up only on a transaction conflict

- Status: Accepted
- Date: 2026-10-31
- Component: limiter
- Related: [ADR-0039](0039-token-bucket-with-whole-interval-refill.md), [ADR-0041](0041-watch-multi-exec-from-go-instead-of-a-lua-script.md), [ADR-0042](0042-one-hash-per-caller-no-expiry-for-now.md), [ADR-0048](0048-the-limiter-reads-the-clock-from-redis.md), [ADR-0049](0049-idle-callers-expire-after-a-full-refill.md)

## Decision

Only a `TxFailedErr` with no retries left returns `ErrRetriesExceeded`; success, `ErrRateLimited` and other errors return as they are.

## Rationale

The counter alone made a request that spent a token (or was denied) on its last attempt report a retry failure; `TestLimitConcurrent` showed 58 of 500 tokens spent on requests reported as failed.
