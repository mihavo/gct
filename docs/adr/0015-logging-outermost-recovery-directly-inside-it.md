# ADR-0015: Logging outermost, recovery directly inside it

- Status: Accepted
- Date: 2026-10-18
- Component: gateway
- Related: [ADR-0014](0014-request-id-is-a-stdlib-uuid-new-v7-carried-in-the-request.md), [ADR-0017](0017-middleware-as-an-exported-interface-with-process-applied-by.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

The middleware chain puts logging first (outermost) and panic recovery right inside it. This amends the guide's "recovery goes outermost" rule (see `guide.md`, Amendments).

## Rationale

Recovery must write the 500 before logging's deferred line runs, or the log says `status=200` for a panicked request. Logging's own code is unlikely to panic, and `net/http` catches such a panic anyway.

## Alternatives rejected

Recovery outermost, as the guide said, because it logs the wrong status.
