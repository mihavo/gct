# ADR-0300: The first known health counts as a change when target probes are kept

- Status: Accepted
- Date: 2027-01-01
- Component: checker
- Related: [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md), [ADR-0282](0282-the-history-view-lists-outages-with-their-result-grouped-into-incidents.md)
- Amends: [ADR-0283](0283-single-probes-are-kept-for-24-hours-and-longer-around-a-change-of-health.md)

## Decision

A ten-minute block of target probes also stays when a target's health becomes known in it for the first time after a start, a sleep or a time without data.

## Rationale

Deleted target probes can't be brought back. The health can have changed while nobody watched, and these target probes show what the checker found afterwards.

## Alternatives rejected

Counting only a change from healthy to unhealthy or back. It keeps less, but a target that was unhealthy after a sleep would lose the target probes that showed it.

## Notes

A target with many gaps keeps more blocks.
