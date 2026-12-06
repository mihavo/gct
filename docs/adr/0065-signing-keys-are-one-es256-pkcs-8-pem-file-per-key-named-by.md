# ADR-0065: Signing keys are one ES256 PKCS#8 PEM file per key, named by their kid

- Status: Accepted
- Date: 2026-11-24
- Component: issuer
- Related: [ADR-0063](0063-one-issuer-binary-with-serve-and-keygen-and-the-old-key.md), [ADR-0066](0066-serve-creates-the-keys-directory-and-the-first-key-when.md), [ADR-0067](0067-keys-are-loaded-in-runserve-and-passed-in-and-a-library.md), [ADR-0080](0080-a-library-signs-the-tokens.md)

## Decision

P-256 keys in `ISSUER_KEYS_DIR` (default `./keys`, a named volume in compose). The file name and the `kid` are the hex of the first 16 bytes of SHA-256 over the public key, and `Load` fails when a file's name differs from the computed kid.

## Rationale

The standard library covers it, signatures and keys are small, a rotation is one more file in the directory, and the header's `kid` cannot disagree with the file.

## Alternatives rejected

RS256 (bigger, nothing here needs RSA), one file holding all keys, and hand-picked key names.
