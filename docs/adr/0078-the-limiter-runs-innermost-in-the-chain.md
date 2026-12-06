# ADR-0078: The limiter runs innermost in the chain

- Status: Accepted
- Date: 2026-10-31
- Component: limiter, gateway
- Related: [ADR-0014](0014-request-id-is-a-stdlib-uuid-new-v7-carried-in-the-request.md), [ADR-0015](0015-logging-outermost-recovery-directly-inside-it.md), [ADR-0017](0017-middleware-as-an-exported-interface-with-process-applied-by.md), [ADR-0040](0040-limiter-state-lives-only-in-redis.md), [ADR-0043](0043-limit-takes-a-ctx-and-limiter-is-exported.md), [ADR-0044](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md), [ADR-0045](0045-main-owns-the-redis-client.md), [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md), [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md)
- Split from: [ADR-0046](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md)

## Decision

`LimiterMiddleware` is last in `Chain`, inside logging and recovery.

## Rationale

Innermost means 429s are logged with a request ID and a panic in the limiter is recovered.

## Alternatives rejected

The limiter first in the chain.
