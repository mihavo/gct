# ADR-0299: On a full disk, stored target probes make room for health

- Status: Accepted
- Date: 2027-01-01
- Component: checker
- Related: [ADR-0266](0266-the-checker-keeps-probing-when-its-history-cant-be-stored.md), [ADR-0277](0277-the-checker-saves-the-time-of-the-latest-results-every-ten-seconds.md)
- Amends: [ADR-0283](0283-single-probes-are-kept-for-24-hours-and-longer-around-a-change-of-health.md), [ADR-0298](0298-old-history-is-deleted-only-after-an-hour-of-undisturbed-running.md)

## Decision

When the disk is full and a change of health can't be saved even without new target probes, the checker deletes the oldest stored target probes to make room. It does so also when they are younger than 24 hours and when it hasn't been running for an hour.

## Rationale

Uptime and outages are what the history is for, and they can't be worked out again. Target probes only add detail to them.

## Alternatives rejected

Keeping every stored target probe for its 24 hours. Changes of health would then wait in memory on a full disk, and a restart would lose them.

## Notes

It deletes up to about 500 target probes at a time, until the change of health fits or none are left. Each deletion is saved on its own, so the space adds up. The time they covered is no longer in `kept`, so the page shows it as not kept.
