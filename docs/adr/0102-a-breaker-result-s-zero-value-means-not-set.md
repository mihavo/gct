# ADR-0102: A breaker result's zero value means not set

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0101](0101-the-breaker-treats-an-unknown-result-as-ignored.md)

## Decision

The named results start at one, so the zero value of `Result` is none of success, failure or ignored. A report that carries it is an unknown result and counts as ignored under ADR-0101.

## Rationale

With success as the zero value, a code path that never sets the result reports a success: it can close a half-open breaker on a failing upstream, or reset the failure count so the breaker never trips. Ignored is the outcome that changes nothing, and starting at one gets it from the rule ADR-0101 already set.

## Alternatives rejected

Putting ignored first so it is the zero value, which is as safe but makes the zero a real result in place of "not set". Leaving success as the zero value and checking every caller in review.

## Notes

Found in the deep review of PR #1. Tracked in GCT-34.
