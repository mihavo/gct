# ADR-0167: The dashboard follows the system's light or dark theme

- Status: Superseded by [ADR-0256](0256-the-dashboard-has-a-theme-switch.md) (the dashboard now has a switch)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0156](0156-the-dashboard-is-styled-with-tailwind-and-shadcn-ui.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md)

## Decision

The dashboard has a light and a dark theme and uses the one the browser reports for the system. It has no switch.

## Alternatives rejected

- A switch in the icon rail, as in the mockups. The choice has to be remembered and applied before the page draws, or it flashes in the wrong theme.
- A light theme only.

## Notes

Both themes have to be checked for every change to the page's look.
