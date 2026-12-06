# ADR-0059: API keys, stored as a hashed Redis string per key

- Status: Accepted, amended by [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md) (the gate no longer looks the key up, the issuer does); [ADR-0079](0079-the-api-key-command-is-renamed-apikey.md) (the key command is now `cmd/apikey`)
- Date: 2026-11-22
- Component: auth
- Related: [ADR-0060](0060-the-auth-lookup-fails-closed-and-is-bounded-by-client.md), [ADR-0061](0061-the-identity-goes-upstream-as-x-client-id-and-the-key-never.md), [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md)

## Decision

The client sends `X-API-Key`. The gate hashes it with SHA-256 (hex) and does `GET auth:<hash>`, whose value is the identity name. Only the hash is stored, with no expiry. `keygen <identity>` is the only thing that creates keys, as a separate command and not an endpoint. The raw key is printed once.

## Rationale

Static keys are enough for the first step of phase 4, and a hash in Redis means a stolen Redis dump does not hold usable keys. A key-creating endpoint on the gate would let any caller mint a key, which defeats the check. Michael chose the Redis store himself and the command under `cmd/`.

## Alternatives rejected

JWT for this step (it is ENG-31), an open `auth/generate` endpoint, and a `redis-cli SET` line in compose with a precomputed hash.
