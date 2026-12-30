# ADR-0269: The dashboard shows a target's last 24 hours and last 90 days

- Status: Superseded by [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md) (30 or 90 days, with a zoom down to single target probes)
- Date: 2026-12-30
- Component: dashboard, checker
- Related: [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md), [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md)
- Amends: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md)

## Decision

The dashboard shows each target's history as a row of bars with its uptime, in two views to switch between: the last 24 hours with one bar for every 15 minutes, and the last 90 days with one bar for each day.

## Rationale

The short view helps with a problem from today, and the long one answers what the uptime was this week.

## Alternatives rejected

- Only the 90 days. In a checker that has just been set up, most bars stay empty for a long time.
- Only the 24 hours. It can't answer what the uptime was this week.

## Notes

ADR-0150 left out graphs and history. Where the history goes on the page, and how the bars look, is not decided here.
