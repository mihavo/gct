# ADR-0014: Request ID is a stdlib `uuid.New()` (v7), carried in the request context

- Status: Accepted, amended by [ADR-0297](0297-the-request-id-is-made-with-uuid-newv7.md) (made with `uuid.NewV7()`)
- Date: 2026-10-17
- Component: gateway
- Related: [ADR-0015](0015-logging-outermost-recovery-directly-inside-it.md), [ADR-0017](0017-middleware-as-an-exported-interface-with-process-applied-by.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

`ServeHTTP` makes the ID, stores it under the `RequestID{}` key with `context.WithValue`, and `Rewrite` reads it to set `X-Request-Id` on `Out`. The same ID goes in the gateway log line.

## Rationale

The context is the only path from `ServeHTTP` to `Rewrite`. Setting the header on `r` was rejected because handlers should not change their request. V7 IDs sort by time in logs.
