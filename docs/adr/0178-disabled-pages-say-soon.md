# ADR-0178: Disabled pages say "Soon"

- Status: Accepted, amended by [ADR-0192](0192-each-page-ends-its-own-soon.md) (each page loses the word by itself)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md), [ADR-0169](0169-the-navigation-shows-gate-and-tailer-as-disabled.md)

## Decision

Gate and Tailer have the word "Soon" under their names in the navigation until their pages exist.

## Rationale

Something other than color has to show that they can't be opened. The mockups draw them like pages that work.

## Alternatives rejected

- A lock icon, which usually means that a permission is missing.
- A dashed outline with a text on hover, which explains itself only to a mouse.

## Notes

The notes that came with the mockups rule out "coming soon", and this goes against them on purpose, as ADR-0169 does for the disabled items.
