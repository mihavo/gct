# ADR-0172: The dashboard asks at once when its tab is shown again

- Status: Accepted, amended by [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md) (coming back from another page works like coming back to a hidden tab), and by [ADR-0219](0219-the-tailer-page-disconnects-while-it-isnt-shown-and-catches-up-later.md) (the Tailer page doesn't mark its lines as old)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md)

## Decision

When a hidden tab is shown again, the dashboard asks for new data at once instead of waiting for its next turn. Until an answer arrives, the rows from before the pause are marked as old, like the rows of a checker that can't be reached.

## Rationale

After an hour in a hidden tab the rows are an hour old, and without the mark they would look current until the answer arrives.

## Notes

ADR-0150 pauses the requests while the tab is hidden. After a short pause the rows can look old for a moment before the answer arrives.
