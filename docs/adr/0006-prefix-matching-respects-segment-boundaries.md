# ADR-0006: Prefix matching respects segment boundaries

- Status: Accepted
- Date: 2026-10-05
- Component: gateway
- Related: [ADR-0005](0005-routing-table-is-a-slice-sorted-longest-prefix-first.md), [ADR-0012](0012-strip-the-route-prefix-and-send-it-in-x-forwarded-prefix.md), [ADR-0013](0013-one-httputil-reverseproxy-per-route-built-at-startup-using.md)

## Decision

A path matches a prefix when it equals the prefix or starts with the prefix plus `/`.

## Rationale

`/authors` must not match `/auth`. Covered by 12 table-driven cases in `server_test.go`.
