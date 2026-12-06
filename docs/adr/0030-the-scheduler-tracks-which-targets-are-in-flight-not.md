# ADR-0030: The scheduler tracks which targets are in flight, not whether a round is running

- Status: Accepted
- Date: 2026-10-23
- Component: checker
- Related: [ADR-0019](0019-one-checker-with-workers-goroutines-on-one-shared-target.md), [ADR-0022](0022-a-worker-s-send-on-results-is-a-select-case.md), [ADR-0031](0031-the-scheduler-is-the-only-owner-of-busy-the-gatherer.md), [ADR-0032](0032-every-channel-send-in-the-checker-sits-in-a-select-with-ctx.md), [ADR-0037](0037-channels-are-closed-in-schedule-in-a-fixed-order.md)

## Decision

`Schedule` keeps `busy map[string]struct{}` and skips a target until its previous check has finished.

## Rationale

A one-round-at-a-time guard made every target wait for the slowest one (a hanging `auth` cut `users` to one check per 1 to 1.5 s). The map keeps the other targets on schedule.

## Alternatives rejected

Enforcing `timeout < interval`, because 8 targets over 4 workers still take two timeouts per round. A bounded pool still stalls when `Workers` targets hang at once, which is accepted.
