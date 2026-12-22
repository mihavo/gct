# ADR-0121: A gateway 502 and a breaker 503 share one error body

- Status: Accepted, amended by [ADR-0129](0129-an-unhealthy-503-sets-retry-after-to-the-poll-interval.md) (the 503 for an unhealthy upstream also sets `Retry-After`)
- Date: 2026-12-21
- Component: gateway
- Related: [ADR-0086](0086-an-upstream-timeout-answers-504.md), [ADR-0113](0113-an-open-breaker-answers-503-with-retry-after.md)

## Decision

A 502 for an upstream that failed or could not be reached and a 503 from an open breaker both answer `{"error":"service unavailable"}`. A client tells them apart by the status code and by `Retry-After`, which only the breaker's 503 sets.

## Rationale

The status code and `Retry-After` already say which case it is, and a shared text tells clients nothing more about the gateway's internals.

## Alternatives rejected

A distinct text for the breaker's 503, such as "circuit breaker open". A distinct text for the 502s, such as "bad gateway".
