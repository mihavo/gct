# ADR-0103: The breaker type is unexported

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md), [ADR-0097](0097-the-breaker-is-set-per-route-with-a-default.md)

## Decision

The breaker type and its constructor are unexported, as `breaker` and `newBreaker` in `internal/gate`. Code outside the package can't name the type, so it can't build one without the constructor.

## Rationale

A zero-value breaker has no clock, a threshold of 0 and generation 0: it panics on its first time check, trips on the first failure and accepts the zero ticket. Only the gate's routes use a breaker, and the transport that drives it lives in the same package, so nothing outside needs the type.

## Alternatives rejected

Making the zero value safe with a fallback clock and a generation check that starts at one, which still leaves a zero threshold and duration that trip at once. Leaving the type exported and relying on the constructor by convention.

## Notes

Inside the package a zero `breaker{}` is still possible; the transport task's review checks that every route builds its breaker with `newBreaker`.

Found in the deep review of PR #1. Tracked in GCT-34.
