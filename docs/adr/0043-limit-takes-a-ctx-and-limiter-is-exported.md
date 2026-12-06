# ADR-0043: `limit` takes a `ctx`, and `Limiter` is exported

- Status: Accepted
- Date: 2026-10-31
- Component: limiter
- Related: [ADR-0040](0040-limiter-state-lives-only-in-redis.md), [ADR-0044](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md), [ADR-0045](0045-main-owns-the-redis-client.md), [ADR-0046](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md), [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md), [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

The caller supplies the context (`r.Context()`, with a timeout later), and the struct no longer stores one. The type is `Limiter`.

## Rationale

A context belongs to one operation, so client disconnects cancel the Redis calls and the limiter can have its own deadline.
