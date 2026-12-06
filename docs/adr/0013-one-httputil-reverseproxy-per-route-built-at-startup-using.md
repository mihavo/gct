# ADR-0013: One `httputil.ReverseProxy` per route, built at startup, using `Rewrite`

- Status: Accepted
- Date: 2026-10-16
- Component: gateway
- Related: [ADR-0005](0005-routing-table-is-a-slice-sorted-longest-prefix-first.md), [ADR-0006](0006-prefix-matching-respects-segment-boundaries.md), [ADR-0012](0012-strip-the-route-prefix-and-send-it-in-x-forwarded-prefix.md)

## Decision

`buildProxy` runs in `buildRoutingTable` and stores the proxy on `Route.Proxy`. `ServeHTTP` calls `route.Proxy.ServeHTTP`.

## Rationale

No per-request setup. `Rewrite` was chosen over `Director`, which cannot safely drop hop-by-hop headers a client adds.
