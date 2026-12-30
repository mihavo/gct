# ADR-0262: An outage starts when the target becomes unhealthy

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0126](0126-a-target-is-unhealthy-after-two-failed-probes-in-a-row.md), [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md)

## Decision

In the history, a target is unhealthy from the target probe that makes it unhealthy, not from the first failed one before it.

## Rationale

The history shows what the page showed and what the gate was told at that time.

## Alternatives rejected

Starting at the first failed target probe. It is closer to the real outage, but the history would call a target unhealthy at a time when the page called it healthy, and earlier entries would have to be corrected.

## Notes

An outage comes out too short by the failure threshold minus one intervals: about 2 s in the demo, and 2 minutes with an interval of 60 s and a threshold of 3.
