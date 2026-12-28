# ADR-0174: The dashboard waits five seconds for an answer

- Status: Accepted, amended by [ADR-0218](0218-the-tailer-sends-a-sign-of-life-every-two-seconds.md) (on the Tailer page the limit counts from the last message of the open stream)
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0154](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md)

## Decision

If an answer to the page's data request hasn't arrived after five seconds, the dashboard treats the checker as unreachable. It then marks its last rows as old, or says that it has none.

## Rationale

A request that hangs would otherwise leave old rows on the page that look current.

## Notes

The five seconds are the page's own limit, for the whole way through the Node server to the checker. An answer that arrives later doesn't count, and the next request can end the state.
