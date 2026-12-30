# ADR-0281: The History view zooms from 90 days to single probes

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard, checker
- Related: [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0166](0166-the-dashboard-has-no-table-view.md), [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md), [ADR-0282](0282-the-history-view-lists-outages-with-their-result-grouped-into-incidents.md), [ADR-0283](0283-single-probes-are-kept-for-24-hours-and-longer-around-a-change-of-health.md), [ADR-0285](0285-the-page-works-out-uptime-bars-and-incidents.md)
- Supersedes: [ADR-0269](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md)

## Decision

The Checker page gets a switch between List and History. History shows every target with its uptime and one bar per day, for the last 30 or 90 days. One target can be zoomed into: several days, one day in bars of 15 minutes, one hour in bars of a minute, and ten minutes with single target probes.

## Rationale

It answers when a target was unhealthy, which targets failed together, and what the target probes returned at that moment.

## Alternatives rejected

- Bars and uptime only. Nobody could see when in a day something happened.
- A zoom that ends at one day. It needs no stored target probes, but it can't show what they returned.

## Notes

The view with the last 24 hours is dropped. One day is a UTC day, so shortly after midnight UTC the current day has hardly any bars. The Table view of the mockup stays out ([ADR-0166](0166-the-dashboard-has-no-table-view.md)), and so does the phone layout.
