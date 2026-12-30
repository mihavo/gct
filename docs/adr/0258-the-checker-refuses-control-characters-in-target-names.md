# ADR-0258: The checker refuses control characters in target names

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0187](0187-the-checker-refuses-a-target-without-a-name.md)

## Decision

The checker doesn't start when a target's name contains a control character, such as a line break, a tab or an escape character. The error names the target. Spaces and letters of any language stay allowed.

## Rationale

The table has one line per target. A line break in a name adds a line, and the checker crashes. A tab shifts the columns, and an escape character can change what the terminal shows.

## Alternatives rejected

- Refusing only line breaks. It prevents the crash, but the other control characters can still garble the table.
