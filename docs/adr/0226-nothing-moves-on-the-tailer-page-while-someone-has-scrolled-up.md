# ADR-0226: Nothing moves on the Tailer page while someone has scrolled up

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md)
- Related: [ADR-0212](0212-a-page-that-reconnects-gets-the-lines-it-missed.md), [ADR-0224](0224-the-tailer-page-has-filters-but-no-pause-no-details-and-no-clear.md)

## Decision

While the Tailer page is scrolled up, the lines on it stay as they are and none drops off. New lines wait and are only counted, such as "38 new lines", and a click on the count jumps to the newest line. Of the waiting lines, the page keeps the newest 2,000. If more have arrived, the dashed row between the old and the new lines says how many are missing.

## Rationale

There is no pause button, and in a burst of 200 lines a second the line someone is reading would be gone after 10 seconds.

## Alternatives rejected

- Dropping the oldest lines as usual. The text doesn't jump but disappears.
- Keeping up to 10,000 lines while scrolled up, which only buys time.

## Notes

Back at the newest line, the page keeps 2,000 lines again and older ones drop off.
