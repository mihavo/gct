# ADR-0240: A line the tailer cut says "Cut at 16 KB"

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0221](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md), [ADR-0225](0225-long-lines-on-the-tailer-page-scroll-sideways.md)

## Decision

A line that the tailer cut because it was too long says "Cut at 16 KB" on the Tailer page.

## Alternatives rejected

- "Cut" alone. It is shorter, but doesn't say where the limit is.
