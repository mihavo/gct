# ADR-0284: The history tells a checker that wasn't running from missing data

- Status: Accepted, amended by [ADR-0295](0295-the-history-answer-says-from-when-on-history-is-kept.md) (days that are no longer kept are no data)
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md), [ADR-0277](0277-the-checker-saves-the-time-of-the-latest-results-every-ten-seconds.md), [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md)
- Amends: [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md)

## Decision

The checker also stores when it was running. Time in which it wasn't, because it was stopped, crashed or its machine slept, is shown as "checker not running". All other time without a known health is shown as "no data". The uptime leaves out both.

## Rationale

It tells whether to look at the checker or at the target.

## Alternatives rejected

One kind for everything. There is less to store and explain, but a night with the laptop off looks the same as a target that didn't exist yet.

## Notes

A day without any known time is "checker not running" if the checker didn't run on that day at all, and "no data" otherwise.
