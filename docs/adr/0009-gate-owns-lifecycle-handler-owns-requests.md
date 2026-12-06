# ADR-0009: Gate owns lifecycle, Handler owns requests

- Status: Accepted
- Date: 2026-10-14
- Component: gateway
- Related: [ADR-0010](0010-gate-fields-exported.md), [ADR-0016](0016-graceful-shutdown-in-main-with-an-8-s-limit.md), [ADR-0064](0064-one-shared-serve-run-for-both-servers.md)

## Decision

`Gate{Config, Server}` builds and starts things. `Handler{Routes *RoutingTable}` implements `ServeHTTP` and is placed directly in `http.Server.Handler` as the catch-all, with no `ServeMux`. `Lookup` is a method on `*Handler`.

## Rationale

A handler in the server's `Handler` field already receives every path, so a mux with only `/` adds nothing. A mux becomes useful only when the gateway serves its own paths, such as `/healthz`. One dynamic handler plus per-route state built at startup was chosen over a separate handler per route.

## Notes

Claude suggested putting `Lookup` on `RoutingTable` so routing tests don't need a handler. Michael put it on `Handler`.
