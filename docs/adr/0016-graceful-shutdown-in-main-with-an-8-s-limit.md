# ADR-0016: Graceful shutdown in `main` with an 8 s limit

- Status: Accepted
- Date: 2026-10-18
- Component: gateway
- Related: [ADR-0009](0009-gate-owns-lifecycle-handler-owns-requests.md), [ADR-0010](0010-gate-fields-exported.md), [ADR-0064](0064-one-shared-serve-run-for-both-servers.md)

## Decision

`main` waits on `NotifyContext(SIGINT, SIGTERM)` or the server's error channel, calls `stop()`, then `Shutdown` with an 8 s timeout. The compose demo sets `stop_grace_period: 10s`.

## Rationale

`ListenAndServe` runs in a goroutine so `main` stays inside `Shutdown` until requests finish. `SIGTERM` is what Docker sends. 8 s stays under Docker's limit, and `stop()` lets a second Ctrl+C kill at once.

## Alternatives rejected

The signal wait in a goroutine (main would exit while `Shutdown` still waits), and `context.Background()` with no limit.
