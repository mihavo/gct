# ADR-0081: A missing API key gets 401

- Status: Accepted
- Date: 2026-11-24
- Component: issuer
- Related: [ADR-0069](0069-a-new-key-is-published-first-and-signs-later-and-the-issuer.md), [ADR-0070](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md), [ADR-0071](0071-a-superseded-key-is-removed-after-the-signer-s-takeover.md), [ADR-0072](0072-the-jwk-type-is-the-issuer-s-own-and-the-handler-owns-its.md)
- Split from: [ADR-0068](0068-a-10-minute-token-a-missing-api-key-is-401-and-the-signing.md)

## Decision

A request with no `X-API-Key` gets 401, matching the gate (ENG-79 asked for 401).
