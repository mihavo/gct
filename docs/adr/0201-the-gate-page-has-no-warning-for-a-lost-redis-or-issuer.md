# ADR-0201: The Gate page has no warning for a lost Redis or issuer

- Status: Accepted
- Date: 2026-12-29
- Component: limiter, auth, dashboard
- Related: [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md), [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0198](0198-the-gate-page-tells-a-gate-without-a-checker-from-one-that-lost-it.md), [ADR-0200](0200-the-gate-page-shows-the-rate-limits-rule-but-no-callers.md)

## Decision

The first version of the Gate page warns only when it has no recent health from the checker. It has no warning for Redis or the issuer, and it never says that the rate limit is being applied.

## Rationale

The gate records neither of them today, and the page claims nothing that the gate doesn't know. Redis errors are in the gate's log.

## Alternatives rejected

- A Redis warning from the last rate limit check. It says nothing while there is no traffic.
- A Redis warning from a check of its own every few seconds, which is a new background job in the gate for one strip.
- An issuer warning as well, as in the mockups. What a failed refresh of the keys should do is still undecided.
