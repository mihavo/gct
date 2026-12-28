# ADR-0169: The navigation shows Gate and Tailer as disabled

- Status: Accepted, amended by [ADR-0192](0192-each-page-ends-its-own-soon.md) (each page is enabled by the pull request that adds it)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0149](0149-the-dashboard-is-a-separate-web-app-in-its-own-directory.md), [ADR-0161](0161-the-dashboard-uses-the-panel-layout.md)

## Decision

The icon rail lists Checker, Gate and Tailer from the first version on. Gate and Tailer are visible but disabled until their pages exist, and so is the "Show in Tailer" button in a target's details.

## Alternatives rejected

- Listing only Checker and leaving the button out until there is a Tailer page.
- No icon rail until there is a second page, which would move the whole page when it arrives.

## Notes

The notes that came with the mockups say to show only pages that exist, and this goes against them on purpose. The issuer has no page in the mockups and is not listed.
