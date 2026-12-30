# ADR-0286: The history answer has daily totals and at most 1,000 outages per target

- Status: Accepted, amended by [ADR-0296](0296-the-history-answer-has-at-most-1-000-times-without-data-per-target.md) (the times without data are limited too)
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0267](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md), [ADR-0270](0270-the-days-of-the-history-are-utc-days.md), [ADR-0285](0285-the-page-works-out-uptime-bars-and-incidents.md)

## Decision

For each target and UTC day the checker sends the healthy and the unhealthy time. It sends the newest 1,000 outages of each target and says from when on they are complete. The page tells when older outages aren't shown.

## Rationale

Day bars and uptime stay exact, and one target that keeps changing its health can't slow the page down for all of them.

## Alternatives rejected

- No limit. In the demo, a target can have up to 14,400 outages a day, about 1 MB in every answer.
- Joining outages less than a minute apart. The history would report healthy time as an outage.

## Notes

Below the level of a day, the time before the oldest outage in the answer can't be drawn as healthy, because its outages aren't known.
