# ADR-0165: The dashboard has status squares and health filters, but no search or sorting

- Status: Accepted, amended by [ADR-0289](0289-the-checker-page-has-a-search-for-targets.md) (the page has a search)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md)

## Decision

Above the list, the first version has the grid of status squares and the health filters with their counts. It has no search and no choice of sort order.

## Rationale

The squares belong to the chosen layout, and the filters also carry the counts. Search and sorting pay off only with many more targets than the six in the demo.

## Alternatives rejected

- The squares without the filters.
- Neither of them, which drops a named part of the layout.
- All four, which adds rules for combining search, filter and sort order.

## Notes

The order is the one from ADR-0150. All of these tools work in the browser alone, so adding one later changes nothing in the checker. A filter can end up with no targets, for example when the last unhealthy one recovers, so the list needs a text for that.
