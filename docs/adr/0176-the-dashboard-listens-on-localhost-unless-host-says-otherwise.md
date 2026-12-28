# ADR-0176: The dashboard listens on localhost unless HOST says otherwise

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0149](0149-the-dashboard-is-a-separate-web-app-in-its-own-directory.md), [ADR-0154](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md), [ADR-0157](0157-the-dashboard-is-published-on-localhost-without-a-login.md)

## Decision

The dashboard's Node server listens on `127.0.0.1` by default. The `HOST` environment variable changes the address, and only the container image sets it, to every address.

## Rationale

The dashboard has no login, so a server started without Docker must not be open to the local network. In a container, `127.0.0.1` is the container itself, and Docker can't pass a request on to a server that listens only there.

## Alternatives rejected

Always listening on every address. It needs no setting, but anyone on the network could open a dashboard that runs without Docker.

## Notes

Compose still publishes the page on `127.0.0.1:3000` only.
