# ADR-0132: A health answer without targets is a failed poll

- Status: Accepted
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md), [ADR-0131](0131-the-gate-refuses-to-start-on-a-checker-url-that-is-not-absolute.md)

## Decision

A `200` whose JSON has no `targets`, or has a `null` or empty one, is a failed poll. The gate keeps its last answer and that answer gets no newer.

## Rationale

A `checker_url` that points at the wrong service shows up as a polling failure. The checker always sends the list and refuses to start with no targets, so it never triggers this.

## Alternatives rejected

Treating it as a good answer, because it clears a known unhealthy state and polling looks fine in the logs although the service is the wrong one.
