# ADR-0019: One `Checker` with `Workers` goroutines on one shared target channel

- Status: Accepted
- Date: 2026-10-21
- Component: checker
- Related: [ADR-0022](0022-a-worker-s-send-on-results-is-a-select-case.md), [ADR-0030](0030-the-scheduler-tracks-which-targets-are-in-flight-not.md), [ADR-0031](0031-the-scheduler-is-the-only-owner-of-busy-the-gatherer.md), [ADR-0032](0032-every-channel-send-in-the-checker-sits-in-a-select-with-ctx.md), [ADR-0037](0037-channels-are-closed-in-schedule-in-a-fixed-order.md)

## Decision

The scheduler sends every target onto a single `c.targets`, and `Workers` goroutines receive from it. The scheduler never picks a worker.

## Rationale

The runtime hands each target to whoever is free, so the split follows real durations. Check times span three orders of magnitude, from about 1 ms to the 2 s timeout.

## Alternatives rejected

`[]chan Target` per worker, round robin, static partitioning (1-3 to worker 1, 4-6 to worker 2), and one `NewChecker` per worker. Each of those delays targets behind a slow one, which breaks the phase's done-when.
