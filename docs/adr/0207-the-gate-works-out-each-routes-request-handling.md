# ADR-0207: The gate works out each route's Request Handling

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, dashboard
- Related: [ADR-0113](0113-an-open-breaker-answers-503-with-retry-after.md), [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md), [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md), [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md), [ADR-0197](0197-the-gate-page-says-testing-for-every-half-open-breaker.md)

## Decision

The gate's status gives the Request Handling of every route: forwarded, turned away, testing or ready to test. The page shows it and doesn't work it out from health and breaker. Between two answers the page counts down the time an open breaker has left, from the gate's own times. When that countdown ends before the next answer, the page says "less than 1s left" and never zero or a negative time.

## Rationale

The rule that health comes before the breaker lives in one place, next to the code that turns requests away.

## Alternatives rejected

- The page applying the rule to health and breaker. The rule would exist in Go and in TypeScript, and the two could drift apart.
- The page switching to "Ready to test" by itself when the countdown ends. It would show a state the gate hasn't confirmed, and the squares, filters and header would have to follow.

## Notes

"Ready to test" can appear up to about two seconds late.
