# ADR-0135: The health poller keeps HTTP/2 without pings

- Status: Superseded by [ADR-0137](0137-the-health-poller-uses-http-1-1-only.md) (the poller now uses HTTP/1.1 only)
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md)

## Decision

The health poller keeps HTTP/2 for an `https` `checker_url` and sets no ping timeouts on its connections.

## Alternatives rejected

- Turning HTTP/2 off for the poller.
- Pinging a silent HTTP/2 connection with `SendPingTimeout` and `PingTimeout` set to one poll interval.

## Notes

When this was decided, polls shared one HTTP/2 connection. If it went silent without closing, every poll reused it and timed out, and in a test it took 251 polls to recover. Since [ADR-0136](0136-each-health-poll-opens-its-own-connection.md) each poll opens its own connection, and in the same test the first poll after the silence succeeded.
