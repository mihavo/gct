# ADR-0163: The targets answer gives probe times and the checker's current time

- Status: Accepted
- Date: 2026-12-28
- Component: checker, dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md)

## Decision

`GET /targets` gives the time each target's latest target probe ended, and the checker's own current time. The dashboard works out every age from these two and adds the time that has passed since the answer arrived. It never compares a probe's time with the browser's clock.

## Rationale

Ages stay right when the browser's clock and the checker's clock differ. A real time also lets the dashboard say since when results have been stale, which an age alone can't do in the checker's time.

## Alternatives rejected

- Only an age, which no clock can make wrong, but the time results stopped would have to come from the browser's clock.
- Only a time, which gives wrong ages whenever the two clocks differ.

## Notes

The age counts from the end of the probe, so a probe that timed out after ten seconds starts at zero. If the checker's clock is corrected, the ages are wrong until the next probe of each target. The dashboard shows times in the browser's time zone, so they match the checker's table only when both use the same one. A target that hasn't been probed yet has no time.
