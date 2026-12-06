# ADR-0010: Gate fields exported

- Status: Accepted
- Date: 2026-10-14
- Component: gateway
- Related: [ADR-0009](0009-gate-owns-lifecycle-handler-owns-requests.md), [ADR-0016](0016-graceful-shutdown-in-main-with-an-8-s-limit.md), [ADR-0064](0064-one-shared-serve-run-for-both-servers.md)

## Decision

`Gate.Config` and `Gate.Server` are exported, and `main` calls `gate.Server.ListenAndServe()`.

## Rationale

Michael's choice, so that `main` could reach the server. An exported method on `*Gate` was suggested as the encapsulated alternative and is still on the review queue.
