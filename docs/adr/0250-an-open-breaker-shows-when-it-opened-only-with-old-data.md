# ADR-0250: An open breaker shows when it opened only with old data

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md), [ADR-0243](0243-an-old-open-breaker-says-was-open-and-when-it-opened.md)

## Decision

While the data is current, the details of a route show the time left of an open breaker, but not when it opened. With old data they show when it opened, as the list does.

## Rationale

The time left already says how long the route stays closed off, and the list shows no opening time with current data either.

## Alternatives rejected

- "Opened at 14:01:55" under the time left, as in the mockup.
