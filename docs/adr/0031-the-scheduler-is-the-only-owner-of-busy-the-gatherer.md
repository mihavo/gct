# ADR-0031: The scheduler is the only owner of `busy`; the gatherer reports finished names on `c.busy`

- Status: Accepted
- Date: 2026-10-23
- Component: checker
- Related: [ADR-0019](0019-one-checker-with-workers-goroutines-on-one-shared-target.md), [ADR-0022](0022-a-worker-s-send-on-results-is-a-select-case.md), [ADR-0030](0030-the-scheduler-tracks-which-targets-are-in-flight-not.md), [ADR-0032](0032-every-channel-send-in-the-checker-sits-in-a-select-with-ctx.md), [ADR-0037](0037-channels-are-closed-in-schedule-in-a-fixed-order.md)

## Decision

`c.busy` is a `chan string`, received in both the outer `select` and the send loop's `select`.

## Rationale

One goroutine owns the map, so it needs no mutex, as the guide's many-writers-one-owner shape suggests. Receiving only in the send loop starved a target, and receiving only in the outer `select` closed a wait cycle with the workers.
