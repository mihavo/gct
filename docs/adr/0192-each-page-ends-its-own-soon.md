# ADR-0192: Each page ends its own "Soon"

- Status: Accepted, amended by [ADR-0231](0231-the-buttons-between-the-pages-come-after-both-pages.md) (the buttons between the pages are turned on together, after both pages work)
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0169](0169-the-navigation-shows-gate-and-tailer-as-disabled.md), [ADR-0178](0178-disabled-pages-say-soon.md), [ADR-0183](0183-the-show-in-tailer-button-says-soon.md)
- Related: [ADR-0191](0191-the-dashboard-needs-only-the-checkers-address-to-start.md)

## Decision

The pull request that adds the Gate or the Tailer page removes the word "Soon" from that page in the navigation and turns on every button that leads to it. A button that leads to a page that doesn't exist yet says "Soon", also on the new Gate page. If the page exists but the program's address isn't set, the button is disabled and says "Not set up".

## Alternatives rejected

- Enabling both pages together. A finished page couldn't be opened until the other one is ready.
- Building the Tailer page first, so that the Gate page never needs the word. The Gate page would have to wait for the bigger change in Go.
