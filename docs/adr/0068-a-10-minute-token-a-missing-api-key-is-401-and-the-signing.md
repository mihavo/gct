# ADR-0068: A 10 minute token

- Status: Accepted
- Date: 2026-11-24
- Component: issuer
- Related: [ADR-0069](0069-a-new-key-is-published-first-and-signs-later-and-the-issuer.md), [ADR-0070](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md), [ADR-0071](0071-a-superseded-key-is-removed-after-the-signer-s-takeover.md), [ADR-0072](0072-the-jwk-type-is-the-issuer-s-own-and-the-handler-owns-its.md)
- Split into: [ADR-0081](0081-a-missing-api-key-gets-401.md), [ADR-0082](0082-the-signing-key-is-a-placeholder-until-eng-80.md)

## Decision

`TokenExpirationInterval` is 10 minutes.

## Rationale

A short token limits what a stolen one can do, while the key rotation interval is a separate and much longer setting (weeks or months, not decided).

## Alternatives rejected

Rotating keys every 10 minutes.
