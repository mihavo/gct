# ADR-0259: The gate refuses to start with `enable_ssl: true`

- Status: Accepted
- Date: 2026-12-30
- Component: gateway
- Related: [ADR-0255](0255-the-issuer-refuses-to-start-with-enable-ssl.md)

## Decision

The gate doesn't start when `enable_ssl` is `true` in its `server` or `status_server` block. The message names the setting and says that the gate serves plain HTTP only and that TLS belongs in a proxy in front of it. `configs/gate.yml` has `false`.

## Rationale

The setting did nothing, so `true` looked as if API keys and tokens were encrypted on their way to the gate when they weren't. The issuer has the same rule.

## Alternatives rejected

- Starting with a warning in the log. It is easy to miss, and the traffic stays unencrypted.
- TLS in the gate. It needs settings for a certificate and a key, a way to reload them and health checks over TLS, which makes it a feature of its own.
