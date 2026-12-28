# ADR-0186: All squares have the same clear outline when results are old

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md), [ADR-0184](0184-a-square-with-a-dashed-outline-is-a-target-that-has-not-been-probed-yet.md)

## Decision

When results are old, every status square has the same clear grey outline. An unhealthy one has a cross, an unknown one a dash, and a healthy one is empty. The outline of a target that hasn't been probed yet stays dashed.

A healthy target whose latest target probe failed looks like any other healthy one then. Its row in the list shows the failed result.

## Rationale

The mockups give old healthy squares a very faint outline, with a contrast of 1.3 to 1. With the healthy filter on, nobody could see which squares match.

## Alternatives rejected

- The faint outline, as in the mockups.
- Healthy squares filled with grey, and only outlined after a failed target probe. All kinds would differ, but the healthy squares would stand out more than the unhealthy ones.
