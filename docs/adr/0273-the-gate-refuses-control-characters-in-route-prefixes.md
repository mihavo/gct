# ADR-0273: The gate refuses control characters in route prefixes

- Status: Accepted
- Date: 2026-12-30
- Component: gateway
- Related: [ADR-0260](0260-a-route-prefix-starts-with-a-slash.md), [ADR-0258](0258-the-checker-refuses-control-characters-in-target-names.md)

## Decision

The gate doesn't start when a route's prefix contains a control character, such as a line break or a tab. The error names the route.

## Rationale

The gate copies the prefix into the `X-Forwarded-Prefix` header, and a header can't contain a line break. Every request to such a route got a `502`, without a hint at startup. Target names in the checker have the same rule.

## Alternatives rejected

- Accepting them, because only an unusual config has such a prefix.
