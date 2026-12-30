# ADR-0293: Every answer of the gate carries its request ID

- Status: Accepted
- Date: 2026-12-30
- Component: gateway
- Related: [ADR-0014](0014-request-id-is-a-stdlib-uuid-new-v7-carried-in-the-request.md)

## Decision

Every answer to a client of the gate has the request ID in an `X-Request-Id` header, both the gate's own answers and those of the upstreams. If an upstream sends an `X-Request-Id` of its own, the gate replaces it.

## Rationale

The ID was only in the body of a few error answers. For a 401, a 429 or a slow 200, nobody could tell which line of the gate's log belonged to it. Because the gate's ID wins, the header always leads to that line.

## Alternatives rejected

- Keeping the upstream's header if there is one. The ID may then not be in the gate's log.
- The header only on answers that the gate writes itself.
- No header.
