# ADR-0173: The dashboard says when no result has ever arrived

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0133](0133-the-health-endpoint-answers-503-when-probe-results-stop.md), [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md)

## Decision

While the checker answers but no target has a result yet, the dashboard says "No results yet". Once the checker also reports that its results are stale, the dashboard adds that no results are arriving. It gives no time, because there is none.

## Rationale

A checker that has just started and one that is stuck from the beginning would otherwise look the same.

## Notes

The mockups show only the checker that has just started. The limit is the one from ADR-0153, counted from the checker's start.
