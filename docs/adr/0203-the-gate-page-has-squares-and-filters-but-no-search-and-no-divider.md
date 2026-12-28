# ADR-0203: The Gate page has squares and filters, but no search and no divider

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md)

## Decision

Above the list of routes are status squares and four filters with their counts: all, turned away, testing and forwarded. A route that is ready to test counts as testing. The page has no search, and the split between the list and the details is fixed.

## Rationale

The Gate and the Checker page work alike.

## Alternatives rejected

- A search by name or prefix as well, which pays off only with many routes and which the Checker page doesn't have.
- The movable divider of the mockups, which needs its own keyboard handling and minimum widths.
- Only the list and the details, after which the two pages look different.
