# ADR-0238: An empty route in the address counts as no name

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md)
- Related: [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md), [ADR-0237](0237-an-empty-target-in-the-address-counts-as-no-name.md)

## Decision

When the Gate page is opened with an empty route in its address, such as `/gate?route=`, it opens as if there were no route in the address. A route that was selected before stays selected. The Checker page does the same with an empty target.

## Alternatives rejected

- Treating it like a name the gate doesn't have. The first route is then selected, the selection from before is lost, and the two pages differ.
