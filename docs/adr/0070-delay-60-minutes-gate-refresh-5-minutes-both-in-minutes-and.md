# ADR-0070: Delay 60 minutes, gate refresh 5 minutes, both in minutes and configurable

- Status: Accepted
- Date: 2026-11-25
- Component: issuer, auth
- Related: [ADR-0068](0068-a-10-minute-token-a-missing-api-key-is-401-and-the-signing.md), [ADR-0069](0069-a-new-key-is-published-first-and-signs-later-and-the-issuer.md), [ADR-0071](0071-a-superseded-key-is-removed-after-the-signer-s-takeover.md), [ADR-0072](0072-the-jwk-type-is-the-issuer-s-own-and-the-handler-owns-its.md), [ADR-0081](0081-a-missing-api-key-gets-401.md), [ADR-0082](0082-the-signing-key-is-a-placeholder-until-eng-80.md)

## Decision

`token_expiration_delay_minutes` is 60 in `configs/issuer.yml` and 1 in compose, and `jwks_refresh_interval_minutes` is 5 in `configs/gate.yml` and 1 in compose. Both are whole minutes, converted to a `Duration` in code.

## Rationale

The delay must be well above the gate's worst case, one refresh plus a failed attempt, and 60 is 12 times 5. The compose values keep the demo short. The unit is in the key name so a bare `60` cannot be read as nanoseconds.

## Alternatives rejected

A `Duration` field in YAML for the issuer, and a delay as a constant.
