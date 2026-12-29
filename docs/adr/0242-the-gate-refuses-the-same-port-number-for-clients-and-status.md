# ADR-0242: The gate refuses the same port number for clients and status

- Status: Accepted
- Date: 2026-12-29
- Component: gateway
- Related: [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md), [ADR-0196](0196-the-gate-refuses-to-start-when-it-cant-open-its-status-port.md)

## Decision

The gate doesn't start when `server` and `status_server` have the same port number, also when their addresses differ. The error says that the two ports must differ.

## Alternatives rejected

- Refusing only when the two addresses overlap. It would allow two separate addresses on one port, but needs rules for host names, IPv4 and IPv6.
- No check. On macOS both ports open when one listens on every address and the other on `127.0.0.1`, and a client can then get the status without a token.
