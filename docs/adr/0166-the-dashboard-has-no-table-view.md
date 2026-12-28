# ADR-0166: The dashboard has no table view

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0162](0162-the-targets-answer-counts-failed-probes-in-a-row.md), [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md)

## Decision

The first version shows the targets only as a list with a detail panel. The table view of the mockups and the switch to it are left out.

## Rationale

The list and the detail panel already show everything the table would, apart from the values ADR-0162 leaves out. With six targets there is little to compare.

## Alternatives rejected

Building both views, which adds a second view to test and brings back sorting by column.

## Notes

The table can be added later without changing the checker.
