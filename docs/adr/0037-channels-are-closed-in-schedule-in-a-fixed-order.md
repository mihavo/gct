# ADR-0037: Channels are closed in `Schedule`, in a fixed order

- Status: Accepted
- Date: 2026-10-26
- Component: checker
- Related: [ADR-0019](0019-one-checker-with-workers-goroutines-on-one-shared-target.md), [ADR-0022](0022-a-worker-s-send-on-results-is-a-select-case.md), [ADR-0030](0030-the-scheduler-tracks-which-targets-are-in-flight-not.md), [ADR-0031](0031-the-scheduler-is-the-only-owner-of-busy-the-gatherer.md), [ADR-0032](0032-every-channel-send-in-the-checker-sits-in-a-select-with-ctx.md)

## Decision

Deferred in this order so they run as `close(c.targets)`, `workers.Wait()`, `close(c.results)`, `gatherer.Wait()`. The gatherer closes `c.busy`, since it is the only sender. `Check` and `GatherAndPresent` return when their input channel closes.

## Rationale

Only a sender closes, and `c.results` has several senders, so the closer runs after the last worker stops. Separate WaitGroups keep the gatherer, which waits for that close, out of the wait that precedes it.

## Alternatives rejected

Closing in each worker (double-close panic on Ctrl+C), closing `c.results` before the wait (a worker sending mid-request panics, reproduced in a test), and one WaitGroup for workers and gatherer.
