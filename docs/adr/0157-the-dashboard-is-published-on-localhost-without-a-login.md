# ADR-0157: The dashboard is published on localhost without a login

- Status: Accepted
- Date: 2026-12-27
- Component: dashboard, infra
- Related: [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md), [ADR-0154](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md)

## Decision

Compose publishes the dashboard on `127.0.0.1:3000` only, and the dashboard has no login. The public deploy example leaves it out until it has one.

## Rationale

Nobody else on the network can open it, so there is no login to build.

## Alternatives rejected

- One shared password checked by the Node server, which adds a secret to manage.
- Signing in with an API key and a token from the issuer. Those keys identify clients of the gate, so every client could open the dashboard, and the page would depend on the issuer.

## Notes

Safety depends on the published address. Anyone who can reach the dashboard's port sees the target names and how they fail.
