# ADR-0145: Each target probe opens its own connection

- Status: Accepted
- Date: 2026-12-27
- Component: checker
- Related: [ADR-0019](0019-one-checker-with-workers-goroutines-on-one-shared-target.md), [ADR-0136](0136-each-health-poll-opens-its-own-connection.md)

## Decision

The checker doesn't reuse connections. Each target probe opens its own and closes it when the probe ends, whatever the target answers.

## Rationale

Every probe then proves that the target still accepts connections. Nothing is left open when the checker stops, and the gate's health poller already works this way.

## Alternatives rejected

Reusing connections. Probes would be faster, but they would no longer prove that a new connection works, their durations would leave out the connection setup, and the checker would have to close idle connections when it stops.

## Notes

Each probe costs a new connection, and a TLS handshake when the target is `https`.

Before this decision, a target whose answer had a body got a new connection on every probe, and one with an empty body reused its connection. The first came from `Check` canceling the request before closing the body.
