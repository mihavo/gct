# ADR-0036: `NewChecker` returns errors for bad config, with no defaults

- Status: Accepted
- Date: 2026-10-26
- Component: checker
- Related: [ADR-0020](0020-an-outcome-enum-on-result-decided-inside-the-worker.md), [ADR-0021](0021-classify-network-errors-with-net-not-syscall.md), [ADR-0035](0035-outcomeunknownerror-is-the-zero-value-of-outcome.md)

## Decision

A non-positive `Interval` or `Timeout`, and duplicate target names, are errors. Claude chose errors when Michael asked for the fix without picking.

## Rationale

`time.NewTicker` panics on a non-positive interval, a zero timeout turns every row into `TIMEOUT`, and two targets with one name starve the second and share one result row. A default would hide a typo.

## Alternatives rejected

Silent defaults for the durations.
