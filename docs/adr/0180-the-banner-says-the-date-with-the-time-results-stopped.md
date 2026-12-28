# ADR-0180: The banner says the date with the time results stopped

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md), [ADR-0174](0174-the-dashboard-waits-five-seconds-for-an-answer.md)

## Decision

The banner over old results always gives the date with the time, such as "No new results since Dec 28, 14:02:07" and "Can't reach the checker", followed by "Last results from Dec 28, 14:02:07". The rows and the header show only the time.

## Rationale

A page that stays open overnight would otherwise say "since 14:02:07" at 14:05 the next day, which looks like three minutes.

## Alternatives rejected

- A date only when the results aren't from today. The page would have to trust the browser's clock to know what today is, and ADR-0163 avoids that clock for ages.
- Only the time, as in the mockups.

## Notes

The date is in the browser's time zone, like the time. After a hidden tab is shown again, there is no banner while the page waits for the answer, so no date either.
