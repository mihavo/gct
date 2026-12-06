# ADR-0080: A library signs the tokens

- Status: Accepted
- Date: 2026-11-24
- Component: issuer
- Related: [ADR-0063](0063-one-issuer-binary-with-serve-and-keygen-and-the-old-key.md), [ADR-0065](0065-signing-keys-are-one-es256-pkcs-8-pem-file-per-key-named-by.md), [ADR-0066](0066-serve-creates-the-keys-directory-and-the-first-key-when.md)
- Split from: [ADR-0067](0067-keys-are-loaded-in-runserve-and-passed-in-and-a-library.md)

## Decision

Tokens are signed with `github.com/golang-jwt/jwt/v5` v5.3.1 (`jwt.NewWithClaims`, `SigningMethodES256`, the `kid` in `Header`).

## Rationale

A JWT signature is the raw r and s bytes, which `ecdsa.SignASN1` does not produce, so the library avoids a hand-rolled trap.

## Alternatives rejected

hand-written signing.

## Notes

ENG-31 still has no written reason for a library on the verifying side.
