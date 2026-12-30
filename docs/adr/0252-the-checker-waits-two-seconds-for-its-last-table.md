# ADR-0252: The checker waits two seconds for its last table

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0016](0016-graceful-shutdown-in-main-with-an-8-s-limit.md), [ADR-0147](0147-the-last-table-goes-below-the-earlier-one.md)

## Decision

After a stop signal the checker waits at most two seconds for its output to take what is left to write, the last table included. Then it says in its log that it gave up on the table, and exits.

## Rationale

When the output is a pipe that nobody reads, a write never ends, and the checker couldn't stop. Writing a table normally takes milliseconds, so two seconds are enough for a slow reader and well below the ten seconds that compose allows.

## Alternatives rejected

- Eight seconds, the limit of the server's shutdown. A stuck checker would take long to stop.
- No last table. It would be missing for everyone, not only when nobody reads.
