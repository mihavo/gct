# ADR-0069: A new key is published first and signs later, and the issuer decides on its own

- Status: Accepted
- Date: 2026-11-25
- Component: issuer
- Related: [ADR-0068](0068-a-10-minute-token-a-missing-api-key-is-401-and-the-signing.md), [ADR-0070](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md), [ADR-0071](0071-a-superseded-key-is-removed-after-the-signer-s-takeover.md), [ADR-0072](0072-the-jwk-type-is-the-issuer-s-own-and-the-handler-owns-its.md), [ADR-0081](0081-a-missing-api-key-gets-401.md)
- Amends: [ADR-0082](0082-the-signing-key-is-a-placeholder-until-eng-80.md)

## Decision

A key signs once its file is older than the delay, and until then it is only published. The newest such key signs, and when no key is old enough the oldest signs, so a fresh install still works.

## Rationale

Gates refresh their key set on their own schedule, so a token signed by a key a gate has not seen gets a 401. Michael first proposed signing at once, then chose the delayed switch, and chose automatic timing over an operator marker to reduce manual work.

## Alternatives rejected

Signing as soon as the file appears, and a marker file or setting that names the signer (Claude offered it). The cost is that file modification time is the clock (ENG-86).
