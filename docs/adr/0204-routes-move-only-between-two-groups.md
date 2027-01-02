# ADR-0204: Routes move only between two groups

- Status: Accepted, amended by [ADR-0307](0307-a-route-with-an-instance-out-needs-attention.md) (a forwarded route with an instance out needs attention too)
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0171](0171-the-selected-target-stays-selected-until-the-user-picks-another.md), [ADR-0179](0179-the-list-sorts-names-the-same-way-in-every-browser.md), [ADR-0203](0203-the-gate-page-has-squares-and-filters-but-no-search-and-no-divider.md)

## Decision

The Gate page's list has two groups, "Needs attention" and "Forwarding". Turned away, testing and ready to test routes are in the first one. Both groups are sorted by name only. A route moves at once when it starts or stops needing attention, and keeps its place while its state changes within a group.

## Rationale

A route in trouble goes from open to ready to test, testing and open again every few seconds, and doesn't jump each time.

## Alternatives rejected

- The most urgent state first within the group, as on the Checker page. A route with an open breaker keeps changing its place.
- Holding every row while the mouse or the focus is in the list or the route is selected, as in the mockups. It prevents clicks on the wrong row, but needs rules for when to let go, and rows can be in the wrong group for a while.

## Notes

The selected route stays selected when it moves or a filter hides it, as [ADR-0171](0171-the-selected-target-stays-selected-until-the-user-picks-another.md) says for targets. When the page opens, the first route in the list is selected. Names are sorted as in [ADR-0179](0179-the-list-sorts-names-the-same-way-in-every-browser.md).
