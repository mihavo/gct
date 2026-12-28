# ADR-0189: Each dashboard page has its own address

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0154](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0169](0169-the-navigation-shows-gate-and-tailer-as-disabled.md)

## Decision

The dashboard's pages are at `/checker`, `/gate` and `/tailer`, and `/` opens the Checker page. The Node server sends the page for exactly these addresses and answers 404 for any other one that isn't a file.

## Rationale

Reload, the back button and bookmarks work on every page.

## Alternatives rejected

- The Checker staying at `/` with no address of its own, because the three pages then don't follow one pattern.
- The page's name after a `#`, which needs no change in the Node server but gives odd addresses that can't carry a filter as cleanly.
- One address for all pages. A reload would always go back to the Checker, and the back button would leave the dashboard.
