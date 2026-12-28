# ADR-0171: The selected target stays selected until the user picks another

- Status: Accepted, amended by [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md) (a link can name the target to select when the page opens), and by [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md) (a page also keeps the selection while another page is open)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md)

## Decision

The target whose details are open stays selected when the order of the list changes or a health filter hides it. Only the user picks another one. When the page opens, the first target in the order of ADR-0150 is selected.

## Rationale

Someone who is reading a target's details doesn't lose them when that target or another one changes health.

## Notes

With a filter on, the detail panel can show a target that isn't in the list. When a target becomes unhealthy, the header, the squares and the list show it, but the detail panel doesn't jump to it. A target that is gone from the answer, because the checker's config changed, can't stay selected, and the page then selects one as it does when it opens.
