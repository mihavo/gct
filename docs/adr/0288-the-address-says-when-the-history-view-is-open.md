# ADR-0288: The address says when the History view is open

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0189](0189-each-dashboard-page-has-its-own-address.md), [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md), [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md)
- Amends: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md)

## Decision

Switching to History changes the address to `/checker?view=history`, and switching to List changes it back. The zoom isn't in the address, so a reload opens the overview.

## Rationale

Reload, bookmarks and the back button work for the view.

## Alternatives rejected

- Leaving the address alone. A reload would always open the list, and the view couldn't be bookmarked.
- The view and the zoom. A link could open one outage, but the address would have to follow every zoom step.

## Notes

Selecting a target or filtering still doesn't change the address.
