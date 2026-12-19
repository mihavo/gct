# ADR-0100: An ignored probe retires its ticket when it frees the slot

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0090](0090-the-breaker-ignores-results-from-before-its-last-state-change.md), [ADR-0096](0096-a-client-disconnect-is-an-ignored-breaker-result.md)

## Decision

When an ignored result frees the half-open probe slot, the breaker advances its generation as it would on a state change, while staying half-open. The abandoned probe's ticket becomes stale, and the next probe gets a ticket of its own.

## Rationale

Without the bump the next probe's ticket is identical to the abandoned one, so a second report of the old ticket counts as the new probe's result. It can free the slot while the new probe is still running and let a second probe through, or close or reopen the breaker on the new probe's behalf. That breaks the single-probe promise, which the breaker itself guarantees. A one-line change closes it without changing the ticket.

## Alternatives rejected

Leaving report-exactly-once to the caller and checking it in the transport review, which makes the single-probe promise depend on code outside the breaker. Giving every admitted request its own ticket id, which also covers duplicates in closed but changes `Ticket` and `Report` beyond what the invariants need.

## Notes

Duplicate reports in closed are unchanged: all tickets there are identical, so one ticket reported as a failure three times still counts three failures. Reporting exactly once stays the caller's contract for that case.

Found in the deep review of PR #1. Tracked in GCT-34.
