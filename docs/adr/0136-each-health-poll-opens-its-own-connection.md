# ADR-0136: Each health poll opens its own connection

- Status: Accepted
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0135](0135-the-health-poller-keeps-http-2-without-pings.md)

## Decision

The health poller doesn't reuse connections. Each poll opens its own and closes it when the poll ends.

## Rationale

Nothing may be left running after the poller stops. When a poll over HTTP/2 was canceled before the response headers arrived, its shared connection and goroutine stayed open: 199 of 200 cancels left one behind.

## Alternatives rejected

- Turning HTTP/2 off for the poller, because it reverses ADR-0135.
- Accepting the leak, because code that starts and stops the poller many times would leave up to one connection behind each time.

## Notes

Each poll costs a new connection, and a TLS handshake when `checker_url` is `https`.
