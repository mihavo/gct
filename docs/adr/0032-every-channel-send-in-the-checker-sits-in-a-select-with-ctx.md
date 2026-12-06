# ADR-0032: Every channel send in the checker sits in a `select` with `ctx.Done()`

- Status: Accepted
- Date: 2026-10-23
- Component: checker
- Related: [ADR-0019](0019-one-checker-with-workers-goroutines-on-one-shared-target.md), [ADR-0022](0022-a-worker-s-send-on-results-is-a-select-case.md), [ADR-0030](0030-the-scheduler-tracks-which-targets-are-in-flight-not.md), [ADR-0031](0031-the-scheduler-is-the-only-owner-of-busy-the-gatherer.md), [ADR-0037](0037-channels-are-closed-in-schedule-in-a-fixed-order.md)

## Decision

The scheduler's send on `c.targets` and the gatherer's send on `c.busy` follow the worker's pattern. `Schedule` defers its log, `ticker.Stop()` and `wg.Wait()`.

## Rationale

After cancel the workers return, so a bare send waits forever and `wg.Wait()` never finishes.

## Alternatives rejected

A timeout on the send (an arbitrary number that drops the signal while nothing is shutting down), draining `c.busy` in the scheduler's `ctx.Done()` case (a timing hole), and `default` after one `ctx.Done()` check.
