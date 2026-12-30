# ADR-0261: A target's uptime is the share of time it was healthy

- Status: Accepted
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0126](0126-a-target-is-unhealthy-after-two-failed-probes-in-a-row.md), [ADR-0138](0138-a-targets-health-is-unknown-until-probes-settle-it.md), [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md)

## Decision

A target's uptime over a period is the time it was healthy, divided by the time it was healthy or unhealthy. Time in which its health is unknown counts as no data and is left out.

## Rationale

The history always agrees with the page and with what the gate acts on, and only changes of health have to be stored.

## Alternatives rejected

- The share of good target probes. A day could show failures although the target was never unhealthy, and every target probe would have to be counted.
- Uptime from health together with the number of failed target probes. It needs a second kind of data to store, explain and test.

## Notes

A target that fails every third target probe never becomes unhealthy at a threshold of 2, so its uptime is 100%. A period without any known time has no uptime, neither 0% nor 100%.
