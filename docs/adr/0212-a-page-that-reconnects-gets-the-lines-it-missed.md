# ADR-0212: A page that reconnects gets the lines it missed

- Status: Accepted
- Date: 2026-12-29
- Component: tailer, dashboard
- Related: [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md), [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md), [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md)

## Decision

Every line has a number, and a page that reconnects says which one it had last. The tailer continues after that line from its memory. If lines are gone by then, the page shows a dashed row that says how many are missing, such as "120 lines are missing". After a restart of the tailer, the row says "The tailer was restarted, lines may be missing".

## Rationale

Nothing is missing or shown twice after a short interruption, and a marker means a real gap.

## Alternatives rejected

- A marker after every interruption and no missed lines, as in the mockups, although the tailer still has them.
- Emptying the page and showing the tailer's latest lines again. What someone was reading jumps away.

## Notes

The numbers start again when the tailer restarts, so a page has to be able to tell one run of the tailer from the next. The tailer can't know how many lines were written while it was down.
