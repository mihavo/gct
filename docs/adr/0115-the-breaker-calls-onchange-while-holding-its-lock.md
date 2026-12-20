# ADR-0115: The breaker calls onChange while holding its lock

- Status: Accepted
- Date: 2026-12-20
- Component: gateway
- Related: [ADR-0114](0114-the-breaker-reports-state-changes-through-a-callback.md)

## Decision

The breaker calls `onChange` from inside `transition`, while it still holds `b.mu`. An `onChange` function must return quickly and must not call the breaker.

## Alternatives rejected

Calling `onChange` after `b.mu` is unlocked. Calling it after unlocking and passing the generation as well, so out-of-order log lines can be sorted.

## Notes

Log lines come out in the order the changes happened. A slow `onChange` makes every `Allow` and `Report` on that route wait, and an `onChange` that calls the breaker deadlocks.
