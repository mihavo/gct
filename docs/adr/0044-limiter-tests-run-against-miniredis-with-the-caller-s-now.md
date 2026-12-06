# ADR-0044: Limiter tests run against miniredis with the caller's `now`

- Status: Accepted
- Date: 2026-10-31
- Component: limiter
- Related: [ADR-0040](0040-limiter-state-lives-only-in-redis.md), [ADR-0043](0043-limit-takes-a-ctx-and-limiter-is-exported.md), [ADR-0045](0045-main-owns-the-redis-client.md), [ADR-0046](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md), [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md), [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

`limiter_test.go` uses `miniredis` and passes `now` into `limit`. The concurrency test asserts that no more than the bucket size is allowed and that the stored tokens equal the bucket size minus the allowed count.

## Rationale

A fake server speaks the real protocol, so the tests run `WATCH` and `EXEC` for real, and a fixed `now` keeps the time cases exact.
