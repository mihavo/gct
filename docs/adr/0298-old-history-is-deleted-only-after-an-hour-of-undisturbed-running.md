# ADR-0298: Old history is deleted only after an hour of undisturbed running

- Status: Accepted, amended by [ADR-0299](0299-on-a-full-disk-stored-target-probes-make-room-for-health.md) (target probes on a full disk)
- Date: 2027-01-01
- Component: checker
- Related: [ADR-0284](0284-the-history-tells-a-checker-that-wasnt-running-from-missing-data.md), [ADR-0294](0294-a-clock-that-is-set-back-a-little-makes-the-history-wait.md), [ADR-0295](0295-the-history-answer-says-from-when-on-history-is-kept.md)
- Amends: [ADR-0267](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md)

## Decision

The checker deletes history that is older than the retention time only when it has been running for at least an hour without a stop, a sleep or a clock that was set back by more than the limit for a gap.

## Rationale

A machine can start with a wrong clock and correct it a moment later. If that clock is a year ahead, a single save would delete everything.

## Alternatives rejected

Deleting with any save. Old history never stays longer than it should, but one wrong second can cost all of it, and it can't be brought back.

## Notes

A checker that never runs for an hour at a time keeps old days in the file. The answer and the page don't show them. A clock that stays wrong for more than an hour can still delete history.
