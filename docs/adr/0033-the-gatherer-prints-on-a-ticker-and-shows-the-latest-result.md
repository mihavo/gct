# ADR-0033: The gatherer prints on a ticker and shows the latest result per target

- Status: Accepted
- Date: 2026-10-24
- Component: checker
- Related: [ADR-0024](0024-the-round-table-prints-to-stdout-not-through-slog.md), [ADR-0025](0025-the-round-table-redraws-in-place-on-a-terminal-only.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0027](0027-colour-is-applied-to-whole-lines-after-the-tabwriter-flush.md)

## Decision

`results` is a map keyed by target name, never cleared, and a ticker at `Config.Interval` prints one row per config target, with `OutcomePending` for targets that have no result.

## Rationale

Printing when `len(results) == len(Targets)` tied the table to the slowest target (3 tables in 3.5 s with one target hanging). A hanging target keeps showing its last result until a new one arrives, which is accepted.
