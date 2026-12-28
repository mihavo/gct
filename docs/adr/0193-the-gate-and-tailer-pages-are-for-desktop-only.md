# ADR-0193: The Gate and Tailer pages are for desktop only

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0168](0168-the-first-version-of-the-dashboard-is-for-desktop-only.md)
- Related: [ADR-0157](0157-the-dashboard-is-published-on-localhost-without-a-login.md)

## Decision

The Gate and Tailer pages have only a desktop layout, like the Checker page. A window that is too narrow for them scrolls sideways.

## Rationale

The reason of [ADR-0168](0168-the-first-version-of-the-dashboard-is-for-desktop-only.md) still holds: the dashboard is published on localhost only, so a phone can't open it.

## Alternatives rejected

- Side panels that fold away in a narrow window, so that the dashboard fits next to a terminal. The Checker page would need the same change.
- The phone layout of the mockups, which roughly doubles the layouts to build and test.
