# ADR-0246: The Gate page's countdown may go up when an answer arrives late

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md)

## Decision

The Gate page works out the time left again from every answer. If an answer takes longer to arrive than the one before, the countdown can go up once, for example from "14s left" to "16s left". The page accepts that.

## Rationale

Answers normally arrive within milliseconds, so it should be rare, and the next answer that arrives on time corrects it.

## Alternatives rejected

- Keeping the lowest time left within one opening. The page would need a rule for when a breaker has opened again, because `opened_at` can differ slightly between answers and moves when the gate's clock is set. With a wrong rule, a new opening would show too little time.
