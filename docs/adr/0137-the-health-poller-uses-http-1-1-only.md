# ADR-0137: The health poller uses HTTP/1.1 only

- Status: Accepted
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0135](0135-the-health-poller-keeps-http-2-without-pings.md), [ADR-0136](0136-each-health-poll-opens-its-own-connection.md)

## Decision

The health poller doesn't use HTTP/2, also when `checker_url` is `https`. This supersedes ADR-0135.

## Rationale

Nothing may be left running after the poller stops. Even with a connection per poll, canceling an HTTP/2 poll after its connection opened and before its request was sent left the connection open, 49 of 100 times at that exact point. Over HTTP/1.1 none was left. One small request every poll interval gains nothing from HTTP/2.

## Alternatives rejected

- Recording each connection and closing it when its poll ends, because it needs about 25 more lines of code.
- Setting `IdleConnTimeout` to one poll interval, because a connection can stay open for that long after the poller stops.
- Accepting the leak, because the rule that nothing is left running would need an exception.

## Notes

A checker, or a proxy in front of it, that speaks only HTTP/2 can't be polled.
