# ADR-0248: The row about missing lines drops off with the line below it

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md), [ADR-0212](0212-a-page-that-reconnects-gets-the-lines-it-missed.md), [ADR-0213](0213-a-slow-page-skips-lines-and-says-so.md)

## Decision

A dashed row on the Tailer page stays as long as the line below it. The tailer leaves out lines only when it has 2,000 newer ones, so a row with a number is at the very top, and the next new line removes it. The page accepts that the row is seldom seen.

## Rationale

The page keeps only the newest 2,000 lines. One that had stayed connected would have dropped the missing lines too.

## Alternatives rejected

- Saying the number in the header as well. It needs a new text and a rule for when it disappears.
- Keeping the row at the top after the line below it is gone. Someone who follows the end still doesn't see it, and it needs a rule for when it goes.

## Notes

The row about a restart of the tailer isn't affected. It has the tailer's new lines below it, often only a few.
