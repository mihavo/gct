# ADR-0168: The first version of the dashboard is for desktop only

- Status: Accepted, amended by [ADR-0193](0193-the-gate-and-tailer-pages-are-for-desktop-only.md) (the rule also covers the Gate and Tailer pages)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0157](0157-the-dashboard-is-published-on-localhost-without-a-login.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md)

## Decision

The first version has only the desktop layout, with the list and the detail panel side by side. A window that is too narrow for it scrolls sideways.

## Rationale

The dashboard is published on localhost only, so a phone can't open it.

## Alternatives rejected

The phone layout of the mockups, with the list and the details as separate screens. It roughly doubles the layouts to build and test.

## Notes

The phone layout becomes useful once the dashboard has a login and can be opened from another device.
