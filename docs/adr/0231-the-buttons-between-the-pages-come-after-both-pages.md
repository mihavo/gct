# ADR-0231: The buttons between the pages come after both pages

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0192](0192-each-page-ends-its-own-soon.md)
- Related: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md), [ADR-0191](0191-the-dashboard-needs-only-the-checkers-address-to-start.md)

## Decision

The pull request that adds the Gate or the Tailer page ends only that page's "Soon" in the navigation. "Show in Tailer" and "Show in Checker" are turned on together, in one pull request after both pages work.

## Rationale

The two pages are built at the same time, and a button from one page to another touches the files of both.

## Alternatives rejected

- Each page turning on the buttons that lead to it, as [ADR-0192](0192-each-page-ends-its-own-soon.md) said. The two pages could then not be built side by side without editing the same files.

## Notes

Until then, "Show in Tailer" on the Checker page keeps saying "Soon", also when the Tailer page can already be opened from the navigation. The Gate page has neither button until they work.
