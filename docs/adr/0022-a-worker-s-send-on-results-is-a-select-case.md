# ADR-0022: A worker's send on `results` is a `select` case

- Status: Accepted
- Date: 2026-10-22
- Component: checker
- Related: [ADR-0019](0019-one-checker-with-workers-goroutines-on-one-shared-target.md), [ADR-0030](0030-the-scheduler-tracks-which-targets-are-in-flight-not.md), [ADR-0031](0031-the-scheduler-is-the-only-owner-of-busy-the-gatherer.md), [ADR-0032](0032-every-channel-send-in-the-checker-sits-in-a-select-with-ctx.md), [ADR-0037](0037-channels-are-closed-in-schedule-in-a-fixed-order.md)

## Decision

`select { case c.results <- result: case <-ctx.Done(): return }`.

## Rationale

A cancelled context does nothing to a goroutine already blocked in a channel send. A `kill -QUIT` dump showed two workers parked in `[chan send]` with no way to hear about shutdown. A dropped result during shutdown costs less than a goroutine that never exits.

## Alternatives rejected

A buffered `results` channel, which moves the limit without removing it.
