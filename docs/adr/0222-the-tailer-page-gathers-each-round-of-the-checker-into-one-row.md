# ADR-0222: The Tailer page gathers each round of the checker into one row

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0033](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md), [ADR-0221](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md)

## Decision

The Tailer page shows the table the checker writes in every round as one row, such as "round at 16:02:06, 3 of 6 not ok". The row opens to show the table. Lines from other sources that arrive in the middle of a round don't break it.

## Rationale

For six targets the checker writes nine lines every two seconds, and a single line from the gate gets lost between them.

## Alternatives rejected

- Every line as it is, so that the page needs no knowledge of the checker's table.
- Folding rounds with the same results together as well, which needs a rule for what counts as the same.

## Notes

- A round ends with its summary line, with "no results", or when the next round of the same source begins.
- Until it ends, the row shows only "round at" and the time.
- Lines of a table whose beginning the page doesn't have, for example because it connected in the middle, are shown as normal lines.
- The page recognizes a round by its text, because the names of the sources come from the config. A change to the checker's table has to change the page too.
