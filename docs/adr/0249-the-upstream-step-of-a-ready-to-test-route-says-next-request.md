# ADR-0249: The upstream step of a ready to test route says "next request"

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard
- Related: [ADR-0205](0205-the-gate-page-draws-the-request-path-in-five-steps.md), [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md)

## Decision

In the request path of a route that is ready to test, the upstream step is yellow and says "next request".

## Rationale

The breaker lets the next request through as its test, so the upstream isn't out of reach. "Not reached" stays for routes that turn requests away.

## Alternatives rejected

- A dashed, grey step as in the mockup. It would look the same as on a route that turns requests away.
