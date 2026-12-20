# ADR-0117: newBreaker rejects a nil onChange

- Status: Accepted
- Date: 2026-12-20
- Component: gateway
- Related: [ADR-0103](0103-the-breaker-type-is-unexported.md), [ADR-0114](0114-the-breaker-reports-state-changes-through-a-callback.md)

## Decision

`newBreaker` returns an error when `onChange` is nil, the same way it does for a threshold or open duration that is not positive.

## Alternatives rejected

Accepting a nil `onChange` as no callback, with `transition` checking for nil before it calls it.

## Notes

Tests that do not check state changes pass a function that does nothing.
