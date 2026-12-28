# ADR-0184: A square with a dashed outline is a target that has not been probed yet

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md)

## Decision

In the grid of status squares, a target that hasn't been probed yet has an empty square with a dashed outline.

## Rationale

When results are old, the squares of healthy targets turn into empty outlines too. With a solid outline, only a slightly lighter line would tell the two apart, and no state is shown by color alone.

## Alternatives rejected

- A solid outline, as in the mockups.
