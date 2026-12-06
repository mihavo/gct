# ADR-0083: `issuer_url` is a base URL

- Status: Accepted
- Date: 2026-11-25
- Component: auth
- Related: [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0073](0073-the-gate-uses-keyfunc-for-the-key-set.md), [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md), [ADR-0077](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md)
- Split from: [ADR-0076](0076-the-proxy-strips-authorization-and-the-issuer-url-is-a-base.md)

## Decision

`issuer_url` is a base URL like a route `location`, and `NewGate` joins `JWKSPath` (`/jwks`) with `url.JoinPath`.

## Rationale

The base URL keeps the config free of an endpoint path and tolerates a trailing slash.

## Alternatives rejected

A full JWKS URL in the config.
