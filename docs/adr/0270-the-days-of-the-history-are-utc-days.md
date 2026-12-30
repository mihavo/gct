# ADR-0270: The days of the history are UTC days

- Status: Accepted, amended by [ADR-0290](0290-all-times-in-the-history-view-are-in-utc.md) (the times in the History view are in UTC too)
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md), [ADR-0182](0182-the-checker-and-the-gate-keep-different-time-zones-in-the-demo.md), [ADR-0269](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md)

## Decision

A day in the 90-day view runs from midnight to midnight in UTC.

## Rationale

It is the simplest rule, and the days are the same for everyone.

## Alternatives rejected

- The browser's time zone. It matches the other times on the page, but two people in different zones can see one outage on different days.
- The checker's time zone. It matches the checker's table, but can disagree with the times on the page.

## Notes

The other times on the page are in the browser's time zone, so the page has to say that the days are in UTC. In Athens in winter, an outage at 01:00 belongs to the day before.
