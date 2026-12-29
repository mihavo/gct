# ADR-0234: A name in the address doesn't change the health or handling filter

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md)
- Related: [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md), [ADR-0171](0171-the-selected-target-stays-selected-until-the-user-picks-another.md), [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md), [ADR-0203](0203-the-gate-page-has-squares-and-filters-but-no-search-and-no-divider.md)

## Decision

When the Checker or the Gate page is opened with a name in its address, that target or route is selected and its details are open. A filter the page remembers stays on, also when it hides the row of that name.

## Alternatives rejected

- Going back to "all" when the filter would hide the named row. The list and the details always agree, but the filter is lost.
- Going back to "all" for every name in the address, also when the filter shows the row anyway.

## Notes

The name in the address wins over the remembered selection only, not over the remembered filter.
