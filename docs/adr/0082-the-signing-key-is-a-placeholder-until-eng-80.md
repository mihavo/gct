# ADR-0082: The signing key is a placeholder until ENG-80

- Status: Superseded by [ADR-0069](0069-a-new-key-is-published-first-and-signs-later-and-the-issuer.md) (the signing key is now chosen by the age of its file)
- Date: 2026-11-24
- Component: issuer
- Related: [ADR-0070](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md), [ADR-0071](0071-a-superseded-key-is-removed-after-the-signer-s-takeover.md), [ADR-0072](0072-the-jwk-type-is-the-issuer-s-own-and-the-handler-owns-its.md)
- Split from: [ADR-0068](0068-a-10-minute-token-a-missing-api-key-is-401-and-the-signing.md)

## Decision

For now the handler signs with the last loaded key, and the rule for choosing among several is left to ENG-80.

## Rationale

File order is a hash order, so "last" is arbitrary once there are two keys. Claude suggested an `active_kid` setting in `issuer.yml` for that.
