# ADR-0191: The dashboard needs only the checker's address to start

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0154](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md)
- Related: [ADR-0169](0169-the-navigation-shows-gate-and-tailer-as-disabled.md), [ADR-0178](0178-disabled-pages-say-soon.md), [ADR-0189](0189-each-dashboard-page-has-its-own-address.md)

## Decision

The Node server reads `GATE_URL` and `TAILER_URL` next to `CHECKER_URL`, and only `CHECKER_URL` is required. A page whose address isn't set stays in the navigation, can't be opened from there, and says "Not set up". An address that is set but malformed stops the start, as it does for `CHECKER_URL`.

## Rationale

A setup with only a checker and the dashboard keeps working after an update.

## Alternatives rejected

- Requiring all three. It needs no extra state, but every existing setup breaks, and someone without a gate has to invent an address.
- Requiring any one of the three, which also allows a dashboard for only the gate or only the tailer. The Checker page then needs the "Not set up" state too.

## Notes

The browser has to learn from the Node server which pages are set up. Someone who opens `/gate` directly while the gate isn't set up gets the page with that text, not "Can't reach the gate".
