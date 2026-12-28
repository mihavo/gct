# ADR-0177: The header counts unknown targets when none is unhealthy

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0126](0126-a-target-is-unhealthy-after-two-failed-probes-in-a-row.md), [ADR-0138](0138-a-targets-health-is-unknown-until-probes-settle-it.md), [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md)

## Decision

When no target is unhealthy but some are unknown, the dashboard's header says how many are unknown, such as "2 of 6 targets unknown". It is grey, because only unhealthy targets make it red.

## Rationale

The mockups have only "9 of 36 targets unhealthy" and "All 36 targets healthy". The second is false while a target is unknown.

## Alternatives rejected

- "4 of 6 targets healthy", which leaves open what the other two are.
- "No targets unhealthy", which hides the unknown ones.

## Notes

When at least one target is unhealthy, the header counts only the unhealthy ones. Before the first result, it says "No results yet".
