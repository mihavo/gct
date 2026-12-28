# ADR-0197: The Gate page says "Testing" for every half-open breaker

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0096](0096-a-client-disconnect-is-an-ignored-breaker-result.md), [ADR-0100](0100-an-ignored-probe-retires-its-ticket-when-it-frees-the-slot.md)

## Decision

A route whose breaker is half-open says "Testing" on the Gate page, whether a breaker probe is running or not. "Ready to test" is only for an open breaker whose time is over.

## Rationale

The breaker's state alone decides the word, as in the mockups.

## Alternatives rejected

- "Ready to test" when no breaker probe is running, because the next request is let through as in the other case. The gate would have to say whether one is running.
- Words of its own, such as "Half-open, waiting for a request", which adds a fifth state to explain.

## Notes

When a client hangs up during a breaker probe, its result is ignored and the breaker stays half-open with a free slot. On a quiet route the page can then say "Testing" for hours while no request is on its way.
