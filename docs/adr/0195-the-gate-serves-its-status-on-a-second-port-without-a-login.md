# ADR-0195: The gate serves its status on a second port without a login

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, dashboard
- Related: [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md), [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md), [ADR-0149](0149-the-dashboard-is-a-separate-web-app-in-its-own-directory.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0157](0157-the-dashboard-is-published-on-localhost-without-a-login.md)

## Decision

An optional `status_server` block in the gate's config opens a second port that serves only the gate's status. It has no auth, and compose doesn't publish it. Without the block, the gate serves no status. The port for clients and its token check stay as they are.

## Rationale

Every path on the port for clients can belong to a route, and every request to it needs a token.

## Alternatives rejected

- The same port with a token. The dashboard would need its own API key and a fresh token every few minutes, every client could read the status, and one path would no longer be free for routes.
- The same port without a token. The port is published, so anyone on the network could read all routes and whether they work.
- The gate sending its status to the dashboard every two seconds. The gate would depend on the dashboard's address and send also when nobody is looking.

## Notes

Safety depends on the network, as in [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md). A deployment that publishes the port shows every route's name, prefix and state.
