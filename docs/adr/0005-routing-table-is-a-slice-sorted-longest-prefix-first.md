# ADR-0005: Routing table is a slice sorted longest-prefix-first

- Status: Accepted
- Date: 2026-10-05
- Component: gateway
- Related: [ADR-0006](0006-prefix-matching-respects-segment-boundaries.md), [ADR-0012](0012-strip-the-route-prefix-and-send-it-in-x-forwarded-prefix.md), [ADR-0013](0013-one-httputil-reverseproxy-per-route-built-at-startup-using.md)

## Decision

`RoutingTable.routes []Route`, built once by `buildRoutingTable`, which parses each location with `url.Parse` (requiring a scheme and host), rejects duplicate prefixes and sorts by prefix length, longest first.

## Rationale

A map gives exact-key lookup only, and its iteration order is random, so overlapping prefixes would resolve differently from run to run. Longest-prefix-wins is what nginx and `http.ServeMux` do. A trie or radix tree was discussed as the faster option for many routes. It could be added later as a second implementation behind the same lookup method and benchmarked.
