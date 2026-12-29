# ADR-0232: A row on the Tailer page shows the date as well

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0220](0220-a-row-on-the-tailer-page-shows-the-time-that-is-in-the-line.md)
- Related: [ADR-0224](0224-the-tailer-page-has-filters-but-no-pause-no-details-and-no-clear.md), [ADR-0225](0225-long-lines-on-the-tailer-page-scroll-sideways.md)

## Decision

The time column of the Tailer page shows the date and the time as the program wrote them, such as "2026/12/29 14:02:07".

## Rationale

The page has no details panel, so a part that the row leaves out can't be read anywhere.

## Alternatives rejected

- Only the time, as in the mockups. The rows are about 11 characters shorter, but the date of a line is lost.
