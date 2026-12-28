# ADR-0154: The dashboard has its own Node server in front of the checker

- Status: Accepted, amended by [ADR-0191](0191-the-dashboard-needs-only-the-checkers-address-to-start.md) (the Node server also reads the addresses of the gate and the tailer)
- Date: 2026-12-27
- Component: dashboard
- Related: [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md), [ADR-0149](0149-the-dashboard-is-a-separate-web-app-in-its-own-directory.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md)

## Decision

A Node server in the dashboard's container sends the page's files and forwards the page's data request to the checker, whose address it reads from `CHECKER_URL`. The browser talks only to this server, and the checker's port stays unpublished.

## Alternatives rejected

- Static files behind Caddy, which also forwards the data request. It needs only a few lines of config and no Node process in production.
- The browser calling the checker directly, which needs a published port and CORS headers on the checker, and would amend ADR-0130.

## Notes

The Node process and its packages have to be kept patched.
