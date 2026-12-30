# ADR-0294: A clock that is set back a little makes the history wait

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md), [ADR-0277](0277-the-checker-saves-the-time-of-the-latest-results-every-ten-seconds.md), [ADR-0284](0284-the-history-tells-a-checker-that-wasnt-running-from-missing-data.md)
- Amends: [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md)

## Decision

When the machine's clock is set back by no more than the limit for a gap, the history waits until the clock has caught up, and nothing recorded is changed. When it is set back further, recording goes on from the new time and replaces what was recorded for the same time. Both apply while the checker runs and between a stop and the next start.

## Rationale

A small correction must not overwrite history. After a big one, the times recorded before were wrong.

## Alternatives rejected

- Always replacing after a restart. Even a correction of one second would overwrite a second of history.
- Always waiting. After a clock that was a day ahead, nothing would be recorded for a day.

## Notes

The limit is the probe timeout plus three intervals.
