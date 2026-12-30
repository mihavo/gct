# ADR-0257: The Gate page's squares work like the Checker page's

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md), [ADR-0203](0203-the-gate-page-has-squares-and-filters-but-no-search-and-no-divider.md), [ADR-0204](0204-routes-move-only-between-two-groups.md)

## Decision

The status squares on the Gate page are sorted by name only, not in the order of the list. They are hidden from screen readers, and the keyboard skips them.

## Rationale

Each route keeps its square when its request handling changes, so a change of color is easy to notice. The list has the same routes with the same words, so nothing is lost without the squares. The two pages work alike.

## Alternatives rejected

- The order of the list, which puts the routes that need attention first. The squares move whenever a route starts or stops needing attention.
- A name for a screen reader on every square. It reads every route twice.
