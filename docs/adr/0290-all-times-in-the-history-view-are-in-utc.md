# ADR-0290: All times in the History view are in UTC

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0182](0182-the-checker-and-the-gate-keep-different-time-zones-in-the-demo.md), [ADR-0269](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md), [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md)
- Amends: [ADR-0270](0270-the-days-of-the-history-are-utc-days.md)

## Decision

The History view shows every date and time in UTC, not only the limits of its days, and says so.

## Rationale

The view is consistent in itself: an outage is listed under the day that its times belong to.

## Alternatives rejected

- The browser's time zone for days and times. It matches the rest of the page, but a day is not the same for everyone, and two days a year have 23 or 25 hours.
- UTC days with times in the browser's time zone. An outage at 01:00 could be listed under the day before.

## Notes

The List view and the other pages keep the browser's time zone, so the same moment can show two different times in List and in History.
