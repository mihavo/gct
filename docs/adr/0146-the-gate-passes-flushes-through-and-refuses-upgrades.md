# ADR-0146: The gate passes flushes through and refuses upgrades

- Status: Accepted, amended by [ADR-0253](0253-the-gate-forwards-an-upgrade-request-without-the-upgrade.md) (the gate forwards the request without the upgrade)
- Date: 2026-12-27
- Component: gateway
- Related: [ADR-0015](0015-logging-outermost-recovery-directly-inside-it.md)

## Decision

The logging middleware's response wrapper has a `Flush` method that flushes the real response writer. It has no `Unwrap` method, so a protocol upgrade such as WebSocket still gets a `502`.

## Rationale

Without `Flush`, a live stream reaches the client only when the upstream has finished or a buffer is full.

## Alternatives rejected

An `Unwrap` method. It also lets upgrades through, which the access log would record as `200`, and `Server.Shutdown` doesn't wait for upgraded connections.
