# ADR-0179: The list sorts names the same way in every browser

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md), [ADR-0175](0175-the-targets-answer-extends-the-shape-of-the-health-answer.md)

## Decision

Targets with the same urgency are sorted by name with English rules, whatever the browser's language is. Numbers in a name count as numbers, so `api-2` comes before `api-10`.

## Alternatives rejected

Sorting by the rules of the browser's language, letter by letter. It puts `api-10` before `api-2`, and names with accents or capital letters can be in a different order on another computer.

## Notes

Names that count as equal, such as `api-2` and `api-02`, stay in the order of the checker's config.
