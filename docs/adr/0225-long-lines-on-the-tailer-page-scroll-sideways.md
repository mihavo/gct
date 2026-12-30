# ADR-0225: Long lines on the Tailer page scroll sideways

- Status: Accepted, amended by [ADR-0251](0251-the-request-id-stays-in-its-place-in-a-line-that-cant-be-split.md) (the request ID stays in its place in a line that can't be split)
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0221](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md), [ADR-0224](0224-the-tailer-page-has-filters-but-no-pause-no-details-and-no-clear.md)

## Decision

Lines are never cut off on the Tailer page. A line that is wider than the window makes the whole list scroll sideways, and all rows keep the same height. The request ID is shown at the end of the row.

## Rationale

The page has no details panel and no wrapping, so the end of a cut line couldn't be read. In the gate's lines about a failed upstream the error comes last.

## Alternatives rejected

- A click that opens the row and shows the full text below it.
- Wrapping every line. A burst of request lines would take twice the space.

## Notes

A line that the tailer itself has cut at 16 KB says so.
