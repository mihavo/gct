# ADR-0124: The gate forwards when it has no fresh health answer

- Status: Accepted
- Date: 2026-12-22
- Component: gateway
- Related: [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md), [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md)

## Decision

The gate trusts the checker's last answer until it reaches a max age. After that, and at startup before the first answer, it forwards requests as if there were no checker.

## Rationale

The breaker still protects each route when health is unknown.

## Alternatives rejected

- Dropping the health data on the first failed poll, because a single lost poll sends traffic back to a service known to be down.
- Keeping the last answer forever, because a service that was down when the checker crashed stays at 503 after it recovers.
- Answering 503 without a fresh answer, because a checker crash takes the whole gateway down.

## Notes

Until the max age passes, a service that has recovered can still get 503.
