# ADR-0062: Clients exchange their API key for a short-lived signed token at a separate issuer program

- Status: Accepted
- Date: 2026-11-23
- Component: auth
- Related: [ADR-0059](0059-api-keys-stored-as-a-hashed-redis-string-per-key.md), [ADR-0060](0060-the-auth-lookup-fails-closed-and-is-bounded-by-client.md), [ADR-0061](0061-the-identity-goes-upstream-as-x-client-id-and-the-key-never.md), [ADR-0073](0073-the-gate-uses-keyfunc-for-the-key-set.md), [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md), [ADR-0076](0076-the-proxy-strips-authorization-and-the-issuer-url-is-a-base.md), [ADR-0077](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md), [ADR-0079](0079-the-api-key-command-is-renamed-apikey.md), [ADR-0083](0083-issuer-url-is-a-base-url.md)

## Decision

The API key from ENG-30 stays as the long-lived credential. `POST /token` on the issuer looks up its hash in Redis and returns an ES256 token. The private signing key lives only in the issuer, and the gate will verify with public keys it fetches (ENG-31).

## Rationale

A shared HS256 secret would let the verifier mint tokens, and an issuer holding the private key does not. The API key already does the job a refresh token would do, so there is no refresh token.

## Alternatives rejected

A stock identity provider (Michael chose to build his own), HS256 with a secret in `.env`, and an endpoint that mints API keys (an open one lets anyone mint a key).
