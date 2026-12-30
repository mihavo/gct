# ADR-0278: The text filter doesn't search a round's column heading

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0222](0222-the-tailer-page-gathers-each-round-of-the-checker-into-one-row.md), [ADR-0227](0227-with-a-text-filter-a-round-shows-the-target-that-matches.md)

## Decision

The text filter of the Tailer page searches a round's first line, its targets and its last line. It doesn't search the line with the column names. A text that is only in the last line shows the whole round.

## Rationale

The column names are the same in every round and one of them is `ERROR`. A search for "error" would show every round, also those in which all targets are fine.

## Alternatives rejected

- Searching every line of a round. A search for "error", "status" or "result" would always show all rounds.
- Leaving out the last line as well. A search for "not ok" would find no rounds, although their last line contains it.
