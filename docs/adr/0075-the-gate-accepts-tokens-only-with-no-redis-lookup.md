# ADR-0075: The gate accepts tokens only, with no Redis lookup

- Status: Accepted
- Date: 2026-11-25
- Component: auth
- Related: [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0073](0073-the-gate-uses-keyfunc-for-the-key-set.md), [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0076](0076-the-proxy-strips-authorization-and-the-issuer-url-is-a-base.md), [ADR-0077](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md), [ADR-0083](0083-issuer-url-is-a-base-url.md)
- Amends: [ADR-0059](0059-api-keys-stored-as-a-hashed-redis-string-per-key.md)

## Decision

`AuthMiddleware` takes a Bearer token, allows ES256 only, requires `exp` and a non-empty `sub`, and uses `sub` as `X-Client-Id`. It does not check Redis. A token stays valid for its 10 minutes after a key is revoked.

## Rationale

The issuer already checked the API key before signing. A lookup per request would bring back the dependency the token removes. The revocation window is the usual price of stateless tokens.

## Alternatives rejected

A lookup of `sub` in Redis, a shorter token lifetime and a deny list. Operator revocation stays with ENG-78.
