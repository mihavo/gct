# ADR-0138: A target's health is unknown until its probes settle it

- Status: Accepted
- Date: 2026-12-24
- Component: checker
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md), [ADR-0127](0127-a-route-finds-its-health-target-by-name.md), [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md)
- Amends: [ADR-0126](0126-a-target-is-unhealthy-after-two-failed-probes-in-a-row.md)

## Decision

A target's health is healthy, unhealthy or unknown. It is unknown from the checker's start until its first good probe makes it healthy, or until enough failed probes in a row make it unhealthy.

## Alternatives rejected

Counting a target as healthy until enough probes have failed, so that the checker needs only two states.

## Notes

With a threshold of 2, a target whose first probe fails stays unknown until the second. Once settled, a target doesn't become unknown again while the checker runs.
