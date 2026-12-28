# ADR-0164: The dashboard says "Failed in a row" and shows the real count

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0162](0162-the-targets-answer-counts-failed-probes-in-a-row.md)

## Decision

The dashboard labels the count of failed target probes "Failed in a row". Below the failure threshold it shows the count against the threshold, such as "1 of 2". From the threshold on it shows the count alone, such as "30". It never uses the word "retry".

## Rationale

The checker doesn't retry a failed target probe. It sends the next one at its usual time. The count keeps growing while a target fails, so it also hints at how long that has been going on.

## Alternatives rejected

- "Retries" and "Next retry", as in the mockups.
- Stopping the count at the threshold, which shows the same "2 of 2" after four seconds and after an hour.
- Always showing the count and the threshold as two separate values, which is the longest text.

## Notes

At the threshold itself the count alone is shown, so with a threshold of 2 the dashboard says "2" and not "2 of 2".
