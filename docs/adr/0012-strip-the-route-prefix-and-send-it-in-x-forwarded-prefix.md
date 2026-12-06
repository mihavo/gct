# ADR-0012: Strip the route prefix, and send it in `X-Forwarded-Prefix`

- Status: Accepted
- Date: 2026-10-16
- Component: gateway
- Related: [ADR-0005](0005-routing-table-is-a-slice-sorted-longest-prefix-first.md), [ADR-0006](0006-prefix-matching-respects-segment-boundaries.md), [ADR-0013](0013-one-httputil-reverseproxy-per-route-built-at-startup-using.md)

## Decision

`/auth/login` on prefix `/auth` reaches the upstream as `/login`, with `X-Forwarded-Prefix: /auth` set via `Header.Set`. With a base path in `location`, `SetURL` joins it in front (`/v1/login`).

## Rationale

Michael's choice, so upstreams don't need to know their gateway prefix but can still build links. `Header.Set` stops a client from injecting its own prefix.
