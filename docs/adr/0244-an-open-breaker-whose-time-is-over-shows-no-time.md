# ADR-0244: An open breaker whose time is over shows no time

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md)

## Decision

If the time of an open breaker was already over in the gate's answer, the Gate page says only "open". A countdown that ends between two answers still says "less than 1s left", as ADR-0207 says.

## Alternatives rejected

- "open, less than 1s left" in both cases. It could stay there for hours and be wrong.
- A text of its own, such as "open, time over", which is one more text to explain.

## Notes

This happens on an unhealthy route. The gate turns every request away before it looks at the breaker, so the breaker stays open after its time.
