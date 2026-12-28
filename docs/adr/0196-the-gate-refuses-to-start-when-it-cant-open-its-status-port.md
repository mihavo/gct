# ADR-0196: The gate refuses to start when it can't open its status port

- Status: Accepted
- Date: 2026-12-29
- Component: gateway
- Related: [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md)

## Decision

If the gate can't open the port of its `status_server` block at startup, it logs the error and doesn't start. If that server fails later, while the gate is running, the gate logs an error and keeps forwarding requests.

## Rationale

A wrong port shows at once, when the gate is deployed. Once the gate serves clients, a problem with the operator's port must not take their traffic down.

## Alternatives rejected

- Logging the error and starting anyway. The dashboard would say that it can't reach the gate while the gate works, with the reason only in the log.
- Stopping in both cases, as the checker does for its own port.
