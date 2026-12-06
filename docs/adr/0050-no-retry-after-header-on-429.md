# ADR-0050: No `Retry-After` header on 429

- Status: Accepted
- Date: 2026-11-01
- Component: limiter
- Related: [ADR-0039](0039-token-bucket-with-whole-interval-refill.md)

## Decision

Skipped for now.

## Rationale

Most gateways do not send it by default, and the gateway has no caller-visible wait time to promise under whole-interval refill.
