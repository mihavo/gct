# ADR-0251: The request ID stays in its place in a line that can't be split

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Amends: [ADR-0225](0225-long-lines-on-the-tailer-page-scroll-sideways.md)
- Related: [ADR-0221](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md)

## Decision

The Tailer page moves the request ID to the end of the row only if it can split the end of the line into fields. Otherwise the ID stays where the program wrote it. This is the case when a line is cut off in the middle of its fields, has more than 50 fields, or has stray spaces or control characters among them. U+007F doesn't count, because the gate writes it unescaped when it is in a request's path.

## Rationale

The complete lines of the gate can all be split. In a line that is cut off, an ID at the end would stand after the place where the line was cut.

## Alternatives rejected

- Looking for `RequestID` in every line and moving it. The text could be part of a quoted value.
