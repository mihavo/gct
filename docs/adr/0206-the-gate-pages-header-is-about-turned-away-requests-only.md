# ADR-0206: The Gate page's header is about turned away requests only

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0177](0177-the-header-counts-unknown-targets-when-none-is-unhealthy.md), [ADR-0197](0197-the-gate-page-says-testing-for-every-half-open-breaker.md)

## Decision

The header says how many routes are turning requests away, such as "2 of 6 routes are turning requests away", in red. When none does but at least one is testing or ready to test, it says "No routes are turning requests away". When all are forwarded, it says "All 6 routes are forwarding requests". Both of these are grey.

## Alternatives rejected

- Counting the routes that are testing or ready to test when none is turned away, as the Checker page does with unknown targets.
- Counting both in one text, such as "1 turned away, 1 testing".

## Notes

A testing route lets one request through and answers the others with `503`, so the second text isn't exact for it. The list, the squares and the filter counts show such a route.
