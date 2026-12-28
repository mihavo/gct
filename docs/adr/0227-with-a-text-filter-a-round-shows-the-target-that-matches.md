# ADR-0227: With a text filter, a round shows the target that matches

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md), [ADR-0222](0222-the-tailer-page-gathers-each-round-of-the-checker-into-one-row.md), [ADR-0224](0224-the-tailer-page-has-filters-but-no-pause-no-details-and-no-clear.md)

## Decision

When the text filter matches one target of a round, the round's row shows that target's result, such as "round at 16:02:06, orders UNREACHABLE". When it matches several, the row says how many, such as "2 targets match". Opening the round shows only the matching targets.

## Rationale

Every round lists every target, so a filter for one name finds every round. The result shows without opening each one.

## Alternatives rejected

- The row for the whole round, such as "3 of 6 not ok", with only the table filtered, as in the mockups.
- Showing only the rounds where the matching target isn't OK. The filter would hide lines that contain the text.

## Notes

A filter that matches the round's first line, such as a time, shows the whole round. Rounds have no level, so the level filter treats them as lines without one.
