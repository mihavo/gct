# ADR-0064: One shared `serve.Run` for both servers

- Status: Accepted
- Date: 2026-11-23
- Component: infra
- Related: [ADR-0009](0009-gate-owns-lifecycle-handler-owns-requests.md), [ADR-0010](0010-gate-fields-exported.md), [ADR-0016](0016-graceful-shutdown-in-main-with-an-8-s-limit.md)

## Decision

The listen, wait for a signal, `Shutdown` with a timeout sequence moved out of `cmd/gate` into `internal/serve`. `Run` returns the listen or shutdown error, and each main keeps its own `shutdownTimeout` constant.

## Rationale

The issuer needs exactly the same logic, and the package gets its own tests (clean stop, listen error, in-flight request finishing, timeout).

## Alternatives rejected

Copying the code into the issuer's main.
