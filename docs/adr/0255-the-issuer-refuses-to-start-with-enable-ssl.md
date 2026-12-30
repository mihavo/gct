# ADR-0255: The issuer refuses to start with `enable_ssl: true`

- Status: Accepted
- Date: 2026-12-30
- Component: issuer
- Related: [ADR-0254](0254-the-issuer-writes-its-log-to-log-file.md)

## Decision

`issuer serve` doesn't start when `server.enable_ssl` is `true`. The message says that the issuer serves plain HTTP only and that TLS belongs in a proxy in front of it. `configs/issuer.yml` has `false`.

## Rationale

The setting did nothing, so `true` looked as if API keys were encrypted on their way to the issuer when they weren't.

## Alternatives rejected

- TLS in the issuer. It needs settings for a certificate and a key, and the gate would have to trust it.
- Only correcting the config and the docs. Someone who sets `true` would still get plain HTTP without a warning.
