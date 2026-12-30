# ADR-0285: The page works out uptime, bars and incidents

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard, checker
- Related: [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md), [ADR-0277](0277-the-checker-saves-the-time-of-the-latest-results-every-ten-seconds.md), [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md), [ADR-0286](0286-the-history-answer-has-daily-totals-and-at-most-1-000-outages-per-target.md)

## Decision

The checker answers with each target's outages and missing time for the whole history, and with single target probes only for one target and period. The dashboard's page works out uptime, bars and incidents from that.

## Rationale

A window on the bars can be dragged without asking the checker each time.

## Alternatives rejected

The checker works out everything. Answers stay small and other programs could read the uptime, but every move of the window is a request, and each zoom level needs an answer of its own.

## Notes

An answer has to include what the checker hasn't written to the file yet. Otherwise a new outage would be missing for up to ten seconds, and with a short stale limit a healthy target could briefly show no data.
