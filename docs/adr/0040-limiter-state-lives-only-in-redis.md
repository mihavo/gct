# ADR-0040: Limiter state lives only in Redis

- Status: Accepted
- Date: 2026-10-30
- Component: limiter
- Related: [ADR-0043](0043-limit-takes-a-ctx-and-limiter-is-exported.md), [ADR-0044](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md), [ADR-0045](0045-main-owns-the-redis-client.md), [ADR-0046](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md), [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md), [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

The in-memory limiter, its mutex and the `in_memory` config flag were dropped. Michael's reason: most gateway limiters use Redis. One shared state also makes the limit hold across gateway instances.

## Alternatives rejected

A config flag that keeps the in-memory table.
