# ADR-0024: The round table prints to stdout, not through slog

- Status: Accepted
- Date: 2026-10-22
- Component: checker
- Related: [ADR-0025](0025-the-round-table-redraws-in-place-on-a-terminal-only.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0027](0027-colour-is-applied-to-whole-lines-after-the-tabwriter-flush.md), [ADR-0033](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md)

## Decision

`presentResults` writes to an `io.Writer` with `text/tabwriter`. slog keeps the events: a worker shutting down, a dropped result, a presentation error.

## Rationale

slog emits one structured record per call, so a table through it arrives as a pile of key-value lines. An `io.Writer` also lets a test pass a `bytes.Buffer`.
