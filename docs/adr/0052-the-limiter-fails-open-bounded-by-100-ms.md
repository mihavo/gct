# ADR-0052: The limiter fails open, bounded by 100 ms

- Status: Accepted
- Date: 2026-11-02
- Component: limiter
- Related: [ADR-0040](0040-limiter-state-lives-only-in-redis.md), [ADR-0043](0043-limit-takes-a-ctx-and-limiter-is-exported.md), [ADR-0044](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md), [ADR-0045](0045-main-owns-the-redis-client.md), [ADR-0046](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md), [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

When Redis fails, the middleware logs at `Error` and lets the request through. The `limit` call runs under a 100 ms context derived from the request.

## Rationale

Losing rate limiting for a few minutes costs less than losing all traffic, and without a deadline every request paid the Redis retry delay (1.7 s in a test). Healthy checks take a few milliseconds.

## Alternatives rejected

Answering 500 or 503 when Redis is down.
