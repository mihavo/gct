# ADR-0045: `main` owns the Redis client

- Status: Accepted
- Date: 2026-10-31
- Component: limiter
- Related: [ADR-0040](0040-limiter-state-lives-only-in-redis.md), [ADR-0043](0043-limit-takes-a-ctx-and-limiter-is-exported.md), [ADR-0044](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md), [ADR-0046](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md), [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md), [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

`main` builds the client from `LIMITER_REDIS_*` (via `RequireEnv`) and passes it to `NewGate`, which passes it to `NewLimiter`; `NewLimiter` only validates the config.

## Rationale

The client's lifetime then belongs to the process, tests inject a miniredis client, and the limiter has no env knowledge. The reason was inferred from the code; Michael did not state one.

## Alternatives rejected

`NewLimiter` building its own client from env vars.
