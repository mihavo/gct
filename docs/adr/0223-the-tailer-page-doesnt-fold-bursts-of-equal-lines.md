# ADR-0223: The Tailer page doesn't fold bursts of equal lines

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md), [ADR-0222](0222-the-tailer-page-gathers-each-round-of-the-checker-into-one-row.md)

## Decision

The first version of the Tailer page shows every line of a burst as its own row. Only the checker's rounds are gathered.

## Rationale

Folding needs rules for what counts as equal, for rows that change while someone reads them, and for how it works with the filters. It can be added later without changing the tailer.

## Alternatives rejected

- Folding more than ten equal INFO lines within a second into one row, as in the mockups.
- Hiding the gate's "bucket state" lines until someone turns them on. The page would hide something nobody chose to hide.

## Notes

Every request the rate limiter checks writes two INFO lines in the gate's log. At 200 lines a second the page's 2,000 lines cover 10 seconds.
