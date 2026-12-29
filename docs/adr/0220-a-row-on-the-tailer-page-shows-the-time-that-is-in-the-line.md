# ADR-0220: A row on the Tailer page shows the time that is in the line

- Status: Accepted, amended by [ADR-0232](0232-a-row-on-the-tailer-page-shows-the-date-as-well.md) (the column shows the date as well)
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md), [ADR-0182](0182-the-checker-and-the-gate-keep-different-time-zones-in-the-demo.md)

## Decision

The time column of the Tailer page shows the time the program wrote in the line, unchanged. A line without a time leaves it empty.

## Alternatives rejected

- The time the tailer read the line, in the browser's time zone. All sources would share one clock.
- The line's time with all programs writing UTC, which reopens [ADR-0182](0182-the-checker-and-the-gate-keep-different-time-zones-in-the-demo.md).

## Notes

The lines have no time zone. In the demo the checker writes Athens time and the gate UTC, so two lines from the same moment can look two hours apart, and three in summer. The order of the rows is the order the tailer read them in, so the times in the column can jump.
