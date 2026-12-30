# ADR-0253: The gate forwards an upgrade request without the upgrade

- Status: Accepted
- Date: 2026-12-30
- Component: gateway
- Amends: [ADR-0146](0146-the-gate-passes-flushes-through-and-refuses-upgrades.md)
- Related: [ADR-0015](0015-logging-outermost-recovery-directly-inside-it.md)

## Decision

The gate removes the `Upgrade` header before it forwards a request, so the upstream answers it like any other request. If an upstream sends `101` anyway, the gate closes that connection and answers `502`. Over HTTP/2 it ends only that request's stream, because other requests share the connection.

## Rationale

The gate doesn't support upgrades. When it passed them on, an upstream could accept one, and the gate's connection to it stayed open after the `502`. HTTP lets a server ignore `Upgrade`, so requests that only offer one, such as `h2c`, work.

## Alternatives rejected

- Answering `501` in the gate. Requests whose upgrade the upstream would ignore would stop working.
- Passing the upgrade on and closing the connection after the `502`. Every try would still open a WebSocket on the upstream.
