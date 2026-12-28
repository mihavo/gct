# ADR-0151: The checker serves the latest probe results on their own endpoint

- Status: Accepted, amended by [ADR-0162](0162-the-targets-answer-counts-failed-probes-in-a-row.md) (the answer also counts failed target probes in a row and gives the failure threshold)
- Date: 2026-12-27
- Component: checker, dashboard
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md), [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md)

## Decision

The checker answers `GET /targets` with the health and the latest target probe of every configured target, as JSON. `GET /health` stays as it is.

## Rationale

The gate's contract stays untouched, and the two endpoints can have different rules for old results.

## Alternatives rejected

- Adding the probe fields to `GET /health`, which ties the dashboard to the answer the gate depends on.
- An append-only log of the target probes that the dashboard reads. It is feasible and gives history, but it needs its own rotation, a disk shared by the checker and the dashboard, and a record of which targets are configured. The first version shows no history.
- Pushing each result as a server-sent event, which runs into the server's write timeout and needs a goroutine and shutdown handling for each open page.

## Notes

The log stays a candidate for the check history in GCT-43. With six targets probed every two seconds it would grow by about 32 MB a day.
