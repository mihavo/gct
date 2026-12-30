# ADR-0271: The first version of the history has no list of outages

- Status: Superseded by [ADR-0282](0282-the-history-view-lists-outages-with-their-result-grouped-into-incidents.md) (outages are listed as incidents, with their result)
- Date: 2026-12-30
- Component: dashboard, checker
- Related: [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md), [ADR-0269](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md)

## Decision

The history shows bars and uptime. It has no list of single outages, and the checker doesn't store why a target became unhealthy.

## Rationale

It is the smallest first version.

## Alternatives rejected

- Storing the reason now without showing it, so that a later list has reasons from the first day.
- Showing the list with the start, end and reason of each outage. It needs more room on the page, a rule for long lists and more data from the checker.

## Notes

The start and the end of each outage follow from the stored history, so a list can be added later. Outages from before that have no reason.
