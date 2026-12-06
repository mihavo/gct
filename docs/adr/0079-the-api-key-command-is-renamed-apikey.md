# ADR-0079: The API key command is renamed `apikey`

- Status: Accepted
- Date: 2026-11-23
- Component: auth
- Related: [ADR-0060](0060-the-auth-lookup-fails-closed-and-is-bounded-by-client.md), [ADR-0061](0061-the-identity-goes-upstream-as-x-client-id-and-the-key-never.md), [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md)
- Amends: [ADR-0059](0059-api-keys-stored-as-a-hashed-redis-string-per-key.md)
- Split from: [ADR-0063](0063-one-issuer-binary-with-serve-and-keygen-and-the-old-key.md)

## Decision

The older `cmd/keygen`, which makes API keys, was renamed `cmd/apikey` (commit `150b1c2`).

## Rationale

Two commands both named `keygen` were confusing.

## Alternatives rejected

Renaming the new subcommand instead.
