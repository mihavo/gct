# ADR-0027: Colour is applied to whole lines after the tabwriter flush

- Status: Accepted
- Date: 2026-10-22
- Component: checker
- Related: [ADR-0024](0024-the-round-table-prints-to-stdout-not-through-slog.md), [ADR-0025](0025-the-round-table-redraws-in-place-on-a-terminal-only.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0033](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md)

## Decision

`presentResults` renders the table into a buffer with `text/tabwriter`, flushes, then splits the lines and wraps each one in its outcome's colour. The header is bold, the timestamp dim, the summary green or red. Colour is on only when the writer is a terminal.

## Rationale

`tabwriter` measures cell width in characters, so an escape sequence inside a cell shifts the columns. `tabwriter.Escape` counts an escaped segment as width one, which still shifts by one. Colouring after the flush leaves the padding already computed. A test strips the escapes and compares against the plain render byte for byte.

## Alternatives rejected

Colouring the `RESULT` cell inside the tabwriter, and `tabwriter.Escape`.
