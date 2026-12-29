# ADR-0243: An old open breaker says "was open" and when it opened

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0209](0209-the-gate-page-treats-old-data-like-the-checker-page-and-drops-the-countdown.md)

## Decision

While the Gate page's data is old, a breaker that was open in the last answer says "was open, opened at 14:01:55".

## Alternatives rejected

- "opened at 14:01:55". It doesn't say whether the breaker was still open in the last answer.
- "was open since 14:01:55". It can read as if the breaker were still open now.
