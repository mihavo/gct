# ADR-0287: The History view reads the history on a change of health and every minute

- Status: Accepted, amended by [ADR-0308](0308-the-history-view-asks-again-when-the-targets-arrive-again.md) (also when the targets arrive again)
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0172](0172-the-dashboard-asks-at-once-when-its-tab-is-shown-again.md), [ADR-0174](0174-the-dashboard-waits-five-seconds-for-an-answer.md), [ADR-0285](0285-the-page-works-out-uptime-bars-and-incidents.md)

## Decision

An open History view asks for the history when it opens, whenever a target's health changes, and otherwise once a minute. The latest ten minutes of single target probes refresh every two seconds while they are shown. The page keeps asking for the current health every two seconds.

## Rationale

A new outage shows up within about two seconds, and once a minute is enough for bars of a day or 15 minutes.

## Alternatives rejected

- Every two seconds, one rule for the whole page. It reads 90 days each time although almost nothing changes.
- Only when the view is opened. An outage that starts later would be missing from the bars.

## Notes

The rules for hidden tabs and for answers that take too long apply here too.
