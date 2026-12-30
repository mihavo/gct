# ADR-0263: Time in which a target wasn't watched is no data

- Status: Accepted, amended by [ADR-0284](0284-the-history-tells-a-checker-that-wasnt-running-from-missing-data.md) (time in which the checker wasn't running is shown on its own), and by [ADR-0294](0294-a-clock-that-is-set-back-a-little-makes-the-history-wait.md) (what happens when the clock is set back)
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0133](0133-the-health-endpoint-answers-503-when-probe-results-stop.md), [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md)

## Decision

When the checker is stopped, or a target gets no probe result for longer than the probe timeout plus three intervals, the time after that target's last result is no data. It counts neither for nor against the uptime. The rule applies to each target on its own.

## Rationale

The history never claims something the checker didn't see.

## Alternatives rejected

- Counting the last known health until the next result. An outage in that time would be reported as uptime.
- Counting it as downtime. Every restart of the checker would lower the uptime of every target.
- One rule for the checker as a whole, like the stale limit. It always agrees with the page, but a target that gets no worker would count as healthy without being probed.

## Notes

The limit is as long as the stale limit of `GET /health`, but that one covers all targets together. A target that waits for a worker can therefore have no data while the page still shows its last health with a growing age.

Storing only changes of health isn't enough. A checker that is suspended and resumes, for example on a laptop that sleeps, sees no change, so the time of each target's latest result has to be stored as well. The gap has to be measured with the wall clock, because Go's monotonic clock can stand still during sleep.
