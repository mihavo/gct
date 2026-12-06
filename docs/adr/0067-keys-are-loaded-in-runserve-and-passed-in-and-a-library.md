# ADR-0067: Keys are loaded in `runServe` and passed in

- Status: Accepted
- Date: 2026-11-24
- Component: issuer
- Related: [ADR-0063](0063-one-issuer-binary-with-serve-and-keygen-and-the-old-key.md), [ADR-0065](0065-signing-keys-are-one-es256-pkcs-8-pem-file-per-key-named-by.md), [ADR-0066](0066-serve-creates-the-keys-directory-and-the-first-key-when.md)
- Split into: [ADR-0080](0080-a-library-signs-the-tokens.md)

## Decision

`runServe` calls `EnsureKey` and `Load` and passes `[]keystore.Key` to `NewIssuer`, which rejects an empty set and hands the keys to the handler.

## Rationale

`NewIssuer` does no file reading, so tests can build an issuer from an in-memory key.

## Alternatives rejected

Loading inside `NewIssuer`.
