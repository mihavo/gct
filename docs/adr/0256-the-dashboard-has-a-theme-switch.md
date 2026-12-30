# ADR-0256: The dashboard has a theme switch

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Supersedes: [ADR-0167](0167-the-dashboard-follows-the-systems-light-or-dark-theme.md)
- Related: [ADR-0156](0156-the-dashboard-is-styled-with-tailwind-and-shadcn-ui.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md)

## Decision

The dashboard has a switch for its theme at the bottom of the icon rail, with the choices System, Light and Dark. System is the default and follows the theme the browser reports. The browser remembers the choice for all pages, and the page applies it before it draws anything.

## Rationale

A person can want another theme for the dashboard than for the rest of the computer. Applying the choice first avoids a flash in the wrong theme on every load.

## Alternatives rejected

- No switch, as before. Changing the dashboard's theme meant changing the whole system's.
- Only Light and Dark. The dashboard would stop following the system after the first use of the switch.

## Notes

Both themes still have to be checked for every change to the page's look.
