# ADR-0161: The dashboard uses the panel layout

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0156](0156-the-dashboard-is-styled-with-tailwind-and-shadcn-ui.md)

## Decision

The dashboard follows direction C, "Panel", of the mockups. A narrow icon rail on the left names the pages. The current page fills a panel next to it, with a header that sums up the state and says how old the latest result is. On the Checker page a grid of status squares sits above the list of targets, and the selected target's details stay open on the right.

## Alternatives rejected

Directions A and B of the same mockups.

## Notes

The mockups also draw a Gate and a Tailer page, which are not part of the first version. Where a mockup and a decision record disagree, the record wins. The mockups themselves are not in the repository.
