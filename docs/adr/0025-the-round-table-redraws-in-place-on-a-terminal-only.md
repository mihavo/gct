# ADR-0025: The round table redraws in place on a terminal only

- Status: Accepted, amended by [ADR-0147](0147-the-last-table-goes-below-the-earlier-one.md) (the last table goes below the earlier one)
- Date: 2026-10-22
- Component: checker
- Related: [ADR-0024](0024-the-round-table-prints-to-stdout-not-through-slog.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0027](0027-colour-is-applied-to-whole-lines-after-the-tabwriter-flush.md), [ADR-0033](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md)

## Decision

`tableWriter` remembers the line count of the last table. On the next round it writes `\x1b[<n>A\x1b[J` to move the cursor up and clear, then draws again. It does this only when the writer is an `*os.File` whose `Stat` reports `os.ModeCharDevice`.

## Rationale

A terminal shows one live table. A pipe, a file and `docker compose logs` get plain appended tables, because escape codes would be stored as text there.

## Alternatives rejected

Always emitting the escape codes, and `golang.org/x/term` as a new dependency.
