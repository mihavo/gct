# ADR-0061: The identity goes upstream as `X-Client-Id` and the key never does

- Status: Accepted
- Date: 2026-11-22
- Component: auth
- Related: [ADR-0059](0059-api-keys-stored-as-a-hashed-redis-string-per-key.md), [ADR-0060](0060-the-auth-lookup-fails-closed-and-is-bounded-by-client.md), [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0079](0079-the-api-key-command-is-renamed-apikey.md)

## Decision

The auth middleware puts the identity on the context under the private `ClientId{}` type. `buildProxy` sets `X-Client-Id` from it, removes a client-supplied `X-Client-Id` when there is none, and always removes `X-API-Key`.

## Rationale

The upstream must be able to trust the identity header, and the raw key is a secret it does not need.
