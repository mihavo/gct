# ADR-0076: The proxy strips `Authorization`

- Status: Accepted
- Date: 2026-11-25
- Component: auth
- Related: [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0073](0073-the-gate-uses-keyfunc-for-the-key-set.md), [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md), [ADR-0077](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md)
- Split into: [ADR-0083](0083-issuer-url-is-a-base-url.md)

## Decision

`buildProxy` deletes `Authorization` next to `X-API-Key`.

## Rationale

A credential that only the gate needs must not reach every upstream, which see `X-Client-Id`.

## Alternatives rejected

Forwarding the token.
