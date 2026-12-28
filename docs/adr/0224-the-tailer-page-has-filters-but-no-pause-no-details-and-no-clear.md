# ADR-0224: The Tailer page has filters, but no pause, no details and no clear

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md), [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md), [ADR-0221](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md), [ADR-0223](0223-the-tailer-page-doesnt-fold-bursts-of-equal-lines.md)

## Decision

The first version of the Tailer page has a text filter, a filter for sources and one for levels: INFO, WARN, ERROR and no level. The list of sources shows the age of each one's last line. The page stays at the newest line until someone scrolls up, and then shows how many new lines there are and jumps back on a click.

## Rationale

"Show in Tailer" fills in the text filter, so that one is needed in any case.

## Alternatives rejected

- A pause button that counts the waiting lines.
- A panel with the full text and the fields of the selected line.
- Wrapping long lines, which gives rows of different heights, and a button that clears the view.

## Notes

All of these work in the browser alone, so each can be added later without changing the tailer. The filters search only the lines on the page.
