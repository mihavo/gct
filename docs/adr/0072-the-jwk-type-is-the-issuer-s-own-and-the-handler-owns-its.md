# ADR-0072: The JWK type is the issuer's own, and the handler owns its keys

- Status: Accepted
- Date: 2026-11-25
- Component: issuer
- Related: [ADR-0068](0068-a-10-minute-token-a-missing-api-key-is-401-and-the-signing.md), [ADR-0069](0069-a-new-key-is-published-first-and-signs-later-and-the-issuer.md), [ADR-0070](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md), [ADR-0071](0071-a-superseded-key-is-removed-after-the-signer-s-takeover.md), [ADR-0081](0081-a-missing-api-key-gets-401.md), [ADR-0082](0082-the-signing-key-is-a-placeholder-until-eng-80.md)

## Decision

`JWK` is a five-field struct with tags in `handler.go`, built from `PublicKey.Bytes()`, with the handler cloning its key slice in `NewHandler` and guarding it with an `RWMutex` (selection and removal under `Lock`, signing outside it, `jwks` under `RLock`).

## Rationale

The jwt library has no JWK type (a separate package, `keyfunc`, does the verifying side). `X` and `Y` on `ecdsa.PublicKey` are deprecated, and `Bytes()` gives both coordinates at full length. Claude suggested `FillBytes` first, and Michael asked for the documented method.

## Alternatives rejected

A library JWK type for the issuer, and reading `X` and `Y` directly.
