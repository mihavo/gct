# ADR-0310: One request counts at most once for an instance's breaker

- Status: Accepted
- Date: 2027-01-02
- Component: gateway
- Related: [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md), [ADR-0304](0304-each-upstream-instance-has-its-own-breaker.md), [ADR-0305](0305-a-retry-goes-to-another-instance-at-once.md)
- Amends: [ADR-0304](0304-each-upstream-instance-has-its-own-breaker.md)

## Decision

The breaker of an instance counts only what that instance did, and one request counts there at most once, however often it was tried there. The note in [ADR-0304](0304-each-upstream-instance-has-its-own-breaker.md) that every attempt counts no longer holds.

## Rationale

A `GET` request to a route with one location that is refused three times counts as one failure today. Counting each attempt would open that breaker much earlier.

## Alternatives rejected

Counting every attempt, as the note in ADR-0304 says.

## Notes

Passing over an instance never uses up its breaker probe.
