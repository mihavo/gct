# ADR-0116: onChange fires only when the breaker's state differs

- Status: Accepted
- Date: 2026-12-20
- Component: gateway
- Related: [ADR-0100](0100-an-ignored-probe-retires-its-ticket-when-it-frees-the-slot.md), [ADR-0114](0114-the-breaker-reports-state-changes-through-a-callback.md), [ADR-0115](0115-the-breaker-calls-onchange-while-holding-its-lock.md)

## Decision

The breaker calls `onChange` only when the new state is different from the old one. The `transition(stateHalfOpen)` that frees the probe slot from half-open still bumps the generation, and does not call `onChange`.

## Alternatives rejected

Calling `onChange` on every `transition`, including half-open to half-open.

## Notes

A freed probe slot leaves no log line.
