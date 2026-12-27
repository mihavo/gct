# ADR-0147: The last table goes below the earlier one

- Status: Accepted
- Date: 2026-12-27
- Component: checker
- Amends: [ADR-0025](0025-the-round-table-redraws-in-place-on-a-terminal-only.md)
- Related: [ADR-0033](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md)

## Decision

When the checker stops, it prints one last table. In a terminal, that table is drawn below the earlier one and not over it.

## Rationale

The log lines of the shutdown have already moved the cursor by then. Drawing in place erased some of them and left part of the old table on the screen.

## Alternatives rejected

- Redrawing in place, because the shutdown log lines would have to move after the table.
- No last table in a terminal, because the table on the screen can be up to one interval old.
