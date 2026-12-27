# ADR-0153: The targets answer keeps old results and marks them stale

- Status: Accepted
- Date: 2026-12-27
- Component: checker, dashboard
- Related: [ADR-0133](0133-the-health-endpoint-answers-503-when-probe-results-stop.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md)

## Decision

When probe results stop, `GET /targets` still answers `200` with the last results and says that they are stale. The limit is the one `GET /health` uses: no result for any target for longer than the probe timeout plus three intervals. The dashboard keeps showing stale rows, clearly marked as old, and does the same with its last rows when it can't reach the checker.

## Rationale

The last known results are useful while someone looks into a problem, as long as they can't be mistaken for current ones.

## Alternatives rejected

Answering `503` like `GET /health` and replacing the rows with an error, which follows one rule for both endpoints but hides the last results when they are needed.

## Notes

The two endpoints answer a frozen checker differently on purpose: the gate must not act on old health, and a person can judge it. A page opened while the checker is unreachable has no earlier rows to show. The limit covers the checker as a whole, so a single target whose probe hangs shows only by the age of its latest probe.
