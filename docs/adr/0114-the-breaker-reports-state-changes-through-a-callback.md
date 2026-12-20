# ADR-0114: The breaker reports state changes through a callback passed to newBreaker

- Status: Accepted
- Date: 2026-12-20
- Component: gateway
- Related: [ADR-0103](0103-the-breaker-type-is-unexported.md), [ADR-0113](0113-an-open-breaker-answers-503-with-retry-after.md)

## Decision

`newBreaker` takes an `onChange` function that the breaker calls with the old and the new state on every state change. Each route's transport passes a function that logs the change with the route's name. `breaker.go` does not log.

## Alternatives rejected

The breaker calling `slog` itself with a route name or logger passed to `newBreaker`. `Allow` and `Report` returning the new state for the transport to compare and log.

## Notes

The change of signature touches every `newBreaker` call in `breaker_test.go`. GCT-96's compose demo reads these log lines to show closed, open, half-open and closed again.
