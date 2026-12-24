# ADR-0135: The health poller keeps HTTP/2 without pings

- Status: Accepted
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md)

## Decision

The health poller keeps HTTP/2 for an `https` `checker_url` and sets no ping timeouts on its connections.

## Alternatives rejected

- Turning HTTP/2 off for the poller.
- Pinging a silent HTTP/2 connection with `SendPingTimeout` and `PingTimeout` set to one poll interval.

## Notes

When an HTTP/2 connection goes silent without closing, every poll reuses it and times out, although the checker accepts new connections. In a test it took 251 polls to recover, which is over 8 minutes at the default interval, and the gate forwards without health during that time. Over HTTP/1.1 the second poll succeeded. A checker polled over plain `http` is not affected.
