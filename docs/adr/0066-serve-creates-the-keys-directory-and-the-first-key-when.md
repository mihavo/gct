# ADR-0066: `serve` creates the keys directory and the first key when none exists

- Status: Accepted
- Date: 2026-11-24
- Component: issuer
- Related: [ADR-0063](0063-one-issuer-binary-with-serve-and-keygen-and-the-old-key.md), [ADR-0065](0065-signing-keys-are-one-es256-pkcs-8-pem-file-per-key-named-by.md), [ADR-0067](0067-keys-are-loaded-in-runserve-and-passed-in-and-a-library.md), [ADR-0080](0080-a-library-signs-the-tokens.md)

## Decision

`EnsureKey` makes the directory with `MkdirAll` and generates one key when no regular `.pem` file is there. `Generate` only generates, and `keygen` still works on a fresh machine.

## Rationale

No manual first run for the compose demo. Claude recommended failing on a missing directory so a typo in `ISSUER_KEYS_DIR` cannot start an issuer with a fresh key in the wrong place, and Michael chose creation. The typo risk is accepted, and compose volumes need a mount either way.

## Alternatives rejected

Generating a new key in memory on every start (a restart would invalidate every issued token, and replicas would publish different key sets).
