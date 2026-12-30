# ADR-0289: The Checker page has a search for targets

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0166](0166-the-dashboard-has-no-table-view.md), [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md)
- Amends: [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md)

## Decision

List and History have a field that searches targets by name. It works together with the health filter: a target is shown when it matches both.

## Alternatives rejected

Leaving the search out, as before.

## Notes

There is still no choice of sort order. The list keeps its order, and History starts with the lowest uptime.
