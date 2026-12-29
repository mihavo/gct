# ADR-0237: An empty target in the address counts as no name

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md)
- Related: [ADR-0171](0171-the-selected-target-stays-selected-until-the-user-picks-another.md), [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md)

## Decision

When the Checker page is opened with an empty target in its address, such as `/checker?target=`, it opens as if there were no target in the address. A target that was selected before stays selected.

## Alternatives rejected

- Treating it like a name the checker doesn't have. The first target is then selected, and the selection from before is lost.

## Notes

No link in the dashboard writes such an address.
