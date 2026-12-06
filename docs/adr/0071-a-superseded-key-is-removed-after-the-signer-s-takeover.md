# ADR-0071: A superseded key is removed after the signer's takeover plus the token lifetime plus a margin

- Status: Accepted
- Date: 2026-11-25
- Component: issuer
- Related: [ADR-0068](0068-a-10-minute-token-a-missing-api-key-is-401-and-the-signing.md), [ADR-0069](0069-a-new-key-is-published-first-and-signs-later-and-the-issuer.md), [ADR-0070](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md), [ADR-0072](0072-the-jwk-type-is-the-issuer-s-own-and-the-handler-owns-its.md), [ADR-0081](0081-a-missing-api-key-gets-401.md), [ADR-0082](0082-the-signing-key-is-a-placeholder-until-eng-80.md)

## Decision

The request that finds a newer signer past `LastModified + delay + TokenExpirationInterval + KeyRemovalErrorMargin` (5 minutes) removes the keys older than that signer. A key newer than the signer, published but not yet signing, is never removed. Removal runs inside the token handler under the write lock.

## Rationale

A token signed just before the takeover is valid for 10 more minutes, so the old key must stay published that long. The gate's refresh time is not part of the sum. Removing everything but the signer at once would drop valid tokens' key and a new key that has not started signing.

## Alternatives rejected

Deleting all other keys at the takeover, and `slices.Clone(slices.DeleteFunc(...))` (the delete edits the caller's array before the clone). Known gaps are ENG-86 (restarts) and ENG-87 (a leaked key).
