# ADR-0183: The "Show in Tailer" button says "Soon"

- Status: Accepted, amended by [ADR-0192](0192-each-page-ends-its-own-soon.md) (the button works once the Tailer page exists)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0169](0169-the-navigation-shows-gate-and-tailer-as-disabled.md), [ADR-0178](0178-disabled-pages-say-soon.md)

## Decision

The disabled "Show in Tailer" button in a target's details has the word "Soon" after its label until the Tailer page exists.

## Rationale

Something other than color has to show that the button doesn't work yet. ADR-0178 uses the same word in the navigation.

## Alternatives rejected

- A grey button without the word, which shows it by color alone.
- Leaving the button out until there is a Tailer page.
