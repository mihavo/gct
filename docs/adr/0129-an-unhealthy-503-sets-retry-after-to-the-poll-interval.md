# ADR-0129: The 503 for an unhealthy upstream sets Retry-After to the poll interval

- Status: Accepted
- Date: 2026-12-22
- Component: gateway
- Related: [ADR-0113](0113-an-open-breaker-answers-503-with-retry-after.md), [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md), [ADR-0125](0125-the-max-age-of-a-health-answer-is-three-poll-intervals.md)
- Amends: [ADR-0121](0121-a-gateway-502-and-a-breaker-503-share-one-error-body.md)

## Decision

The 503 for an upstream the checker reports as unhealthy carries `Retry-After` set to the gate's health poll interval in whole seconds, rounded up, and answers `{"error":"service unavailable"}` like the breaker's 503.

## Rationale

One poll interval is the earliest the gate can learn anything new, and clients handle both 503s the same way.

## Alternatives rejected

- A longer fixed time such as 10 s, which makes clients wait longer than needed after a quick recovery and is a guess.
- No `Retry-After`, which leaves each client to pick its own retry timing.

## Notes

The value is a minimum and not a promise, so a client may retry many times during a long outage. A client can't tell the two 503s apart.
