# ADR-0063: One `issuer` binary with `serve` and `keygen`

- Status: Accepted
- Date: 2026-11-23
- Component: issuer
- Related: [ADR-0065](0065-signing-keys-are-one-es256-pkcs-8-pem-file-per-key-named-by.md), [ADR-0066](0066-serve-creates-the-keys-directory-and-the-first-key-when.md), [ADR-0067](0067-keys-are-loaded-in-runserve-and-passed-in-and-a-library.md), [ADR-0080](0080-a-library-signs-the-tokens.md)
- Split into: [ADR-0079](0079-the-api-key-command-is-renamed-apikey.md)

## Decision

`issuer serve` runs the HTTP server and `issuer keygen` adds a signing key as a separate process.

## Rationale

Michael wants the checker to only probe and the tailer to only read logs, so key handling needs its own program. A CLI cannot change a running server's memory, so signing keys live in a directory both read.

## Alternatives rejected

A key-minting POST endpoint.
