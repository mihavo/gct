# ADR-0150: The dashboard shows each target's health and latest probe result

- Status: Accepted, amended by [ADR-0162](0162-the-targets-answer-counts-failed-probes-in-a-row.md) (the page also shows how many target probes failed in a row) and by [ADR-0269](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md) (the page also shows the history)
- Date: 2026-12-27
- Component: dashboard
- Related: [ADR-0138](0138-a-targets-health-is-unknown-until-probes-settle-it.md), [ADR-0149](0149-the-dashboard-is-a-separate-web-app-in-its-own-directory.md)

## Decision

The first version of the dashboard is one read-only page. For each target it shows the health, and the result, status code, duration and age of the latest target probe. Unhealthy targets come first, then unknown ones, then healthy ones. The page asks for new data every two seconds and pauses while its tab is hidden.

## Rationale

The latest result tells why a target is unhealthy.

## Alternatives rejected

- Names and health only, because the reason for an unhealthy target would still have to be looked up in the checker's log.
- Target health next to the breaker state of each route, because the gate doesn't serve that state today.

## Notes

There are no graphs and no history. A healthy target can show a failed target probe, because at the default threshold it takes two in a row to make it unhealthy.
