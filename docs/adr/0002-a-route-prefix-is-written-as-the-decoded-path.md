# ADR-0002: A route prefix is written as the decoded path

- Status: Accepted
- Date: 2026-12-30
- Component: gateway
- Related: [ADR-0260](0260-a-route-prefix-starts-with-a-slash.md)

## Decision

The gate accepts prefixes with `%`, `?` or `#` and compares them with the decoded path. The gate's reference page and the advice on a `404` say that a prefix is written decoded and without a query or a fragment.

## Rationale

A path can contain these characters in encoded form, so refusing them would forbid valid prefixes.

## Alternatives rejected

- Refusing prefixes with these characters. The mistake would show at startup, but a service whose paths contain an encoded `%`, `?` or `#` couldn't have such a prefix.

## Notes

The prefix `/a%20b` doesn't match a request for `/a%20b`. The prefix `/a b` does.
