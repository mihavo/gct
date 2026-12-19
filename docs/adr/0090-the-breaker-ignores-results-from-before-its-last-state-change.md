# ADR-0090: The breaker ignores results from before its last state change

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md)

## Decision

A request reports its result to the breaker only if the breaker has not changed state since that request was let through. A result from a request let through before the last state change is ignored, so only the probe's result can move the breaker out of half-open.

## Rationale

No reason was stated. The choice was made when Michael was shown that a slow request let through while the breaker was closed can finish after the breaker has opened. Its success says nothing about the upstream's health at that point, and counting it could close the breaker a second after it opened.

## Alternatives rejected

Counting every result, whatever state the breaker was in when the request was let through. No reason was stated.

## Notes

Each request that is let through has to carry something that identifies the state it was admitted in, and the breaker checks it when the result comes back. That makes the breaker struct slightly larger.

Tracked in ENG-34, with the invariants listed there.
