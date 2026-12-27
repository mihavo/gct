# ADR-0148: Target probes use HTTP/1.1 only

- Status: Accepted
- Date: 2026-12-27
- Component: checker
- Related: [ADR-0137](0137-the-health-poller-uses-http-1-1-only.md), [ADR-0145](0145-each-target-probe-opens-its-own-connection.md)

## Decision

The checker doesn't use HTTP/2, also when a target is `https`.

## Rationale

ADR-0145 needs every connection to close with its probe. Over HTTP/2, a probe that timed out just as the TLS handshake finished left its connection open, and the next probe used it. That probe reported `OK` for a target that no longer accepted connections. With timeouts close to the handshake time, 130 of 4,161 timed-out probes left a connection open. Over HTTP/1.1 it was 0 of 12,869.

## Alternatives rejected

- Recording each connection and closing it when its probe ends, because it needs more code and only helps targets that speak nothing but HTTP/2.
- Accepting the leak, because a probe could report `OK` without proving that the target accepts connections.

## Notes

A target that speaks only HTTP/2 can't be probed and shows `ERROR`.
