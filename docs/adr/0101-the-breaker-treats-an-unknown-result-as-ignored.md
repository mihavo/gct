# ADR-0101: The breaker treats an unknown result as ignored

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0096](0096-a-client-disconnect-is-an-ignored-breaker-result.md), [ADR-0100](0100-an-ignored-probe-retires-its-ticket-when-it-frees-the-slot.md)

## Decision

A reported result that is neither success nor failure counts as ignored in every state. In half-open, an unknown value on the probe frees the slot and retires its ticket like an ignored result.

## Rationale

The breaker waits for the probe's one report before it lets the next request through. If an unknown value changed nothing, the slot would stay held with no report left to come, and the breaker would reject all traffic until restart. Closed already leaves the count unchanged for an unknown value, so one rule covers both states.

## Alternatives rejected

Counting an unknown value as a failure, which keeps traffic flowing but lets a caller bug open the breaker on a healthy upstream, the outcome ADR-0096 rejected for client disconnects. Leaving the slot held, which turns a caller bug into a gateway-wide outage.

## Notes

Found in the deep review of PR #1. Tracked in GCT-34.
