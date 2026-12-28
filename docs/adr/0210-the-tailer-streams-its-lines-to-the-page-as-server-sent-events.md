# ADR-0210: The tailer streams its lines to the page as server-sent events

- Status: Accepted
- Date: 2026-12-29
- Component: tailer, dashboard
- Related: [ADR-0057](0057-one-line-channel-and-one-printer-with-streamall-owning-the.md), [ADR-0146](0146-the-gate-passes-flushes-through-and-refuses-upgrades.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0154](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md), [ADR-0155](0155-the-dashboard-is-built-with-vite-react-and-hono.md)

## Decision

The tailer serves its lines over HTTP as server-sent events. The Tailer page keeps one connection open, through the Node server, and lines appear as they are read.

## Rationale

Lines appear at once.

## Alternatives rejected

- Polling with a position: the tailer keeps the latest lines in memory and the page asks every second for what came after the last one it has. Lines are up to a second late, and nothing has to be held for each open page.
- WebSocket, which also carries messages from the page to the tailer. The page has none to send, and Go's standard library has no WebSocket server.
- The Node server reading the log files itself. The page wouldn't show the tailer's own stream, and rotation and half lines would have to be solved again in TypeScript.

## Notes

[ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md) rejected server-sent events for the checker because of its write timeout and the work for each open page. The tailer has no server yet, so it can start without a write timeout for this answer, but the work remains: something for each open page that can't hold back the others, and a way to end open streams when the tailer stops, which has five seconds in compose. The Node server reads whole answers today and has to pass this one on piece by piece.
