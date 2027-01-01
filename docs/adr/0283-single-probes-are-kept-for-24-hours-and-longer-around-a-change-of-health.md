# ADR-0283: Single probes are kept for 24 hours, and longer around a change of health

- Status: Accepted, amended by [ADR-0299](0299-on-a-full-disk-stored-target-probes-make-room-for-health.md) (target probes on a full disk), and by [ADR-0300](0300-the-first-known-health-counts-as-a-change-when-target-probes-are-kept.md) (what counts as a change of health)
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0267](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md), [ADR-0277](0277-the-checker-saves-the-time-of-the-latest-results-every-ten-seconds.md), [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md)
- Amends: [ADR-0277](0277-the-checker-saves-the-time-of-the-latest-results-every-ten-seconds.md)

## Decision

The checker stores every target probe with its time, result, status code, duration and failures in a row. After 24 hours it keeps only the ten-minute blocks in which a target's health changed, and the block before when the change is in the first minute. Those stay as long as the rest of the history. There is no setting for the 24 hours.

## Rationale

An outage from last month can still be looked at probe by probe, and one setting less has to be checked and explained.

## Alternatives rejected

- A setting for the 24 hours. It can be added later without changing the file.
- Deleting every target probe after 24 hours. The deepest levels would then work only for the last day.

## Notes

The target probes are written together with the times of the latest results, in the same write every ten seconds. For six targets probed every two seconds, 24 hours take about 5 MB. Where none are kept, the page says so and doesn't zoom further. Health, outages and uptime never depend on the stored target probes.
