# ADR-0277: The checker saves the time of the latest results every ten seconds

- Status: Accepted, amended by [ADR-0283](0283-single-probes-are-kept-for-24-hours-and-longer-around-a-change-of-health.md) (the same write also has the single target probes)
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md), [ADR-0264](0264-the-checker-keeps-its-history-in-a-sqlite-file.md), [ADR-0266](0266-the-checker-keeps-probing-when-its-history-cant-be-stored.md)

## Decision

Every ten seconds the checker saves when each target's latest result arrived, with one write for all targets. A change of health is saved at once, and a normal stop saves everything.

## Rationale

A crash loses about ten seconds at most, which is barely visible in a bar of 15 minutes, and it takes only about 8,600 writes a day.

## Alternatives rejected

- Saving with every result. A crash loses almost nothing, but the demo would write about 260,000 times a day.
- Saving every minute. A crash loses up to a minute, about 7% of a bar of 15 minutes.

## Notes

The lost time is no data. While the checker runs, gaps are found from the results themselves, so a limit shorter than ten seconds still works.
