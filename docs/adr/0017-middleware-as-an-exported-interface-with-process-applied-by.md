# ADR-0017: Middleware as an exported interface with `Process`, applied by `Chain`

- Status: Accepted
- Date: 2026-10-18
- Component: gateway
- Related: [ADR-0014](0014-request-id-is-a-stdlib-uuid-new-v7-carried-in-the-request.md), [ADR-0015](0015-logging-outermost-recovery-directly-inside-it.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

`type Middleware interface { Process(next http.Handler) http.Handler }`, each concern a struct type, `Chain` wraps in reverse so the first entry is outermost.

## Rationale

Michael's choice; structs can hold settings later (rate limiter state). Exported so middlewares can live outside `package gate`.

## Alternatives rejected

Plain `func(http.Handler) http.Handler` values, and an unexported `process` method.
