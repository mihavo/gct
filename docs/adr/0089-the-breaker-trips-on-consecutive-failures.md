# ADR-0089: The breaker trips on consecutive failures

- Status: Accepted
- Date: 2026-12-15
- Component: gateway
- Related: [ADR-0087](0087-retry-get-and-head-on-refused-connections-only.md)

## Decision

The circuit breaker counts failed requests while it is closed and opens once the count reaches a threshold. A successful request in the closed state sets the count back to 0, so only failures in a row trip the breaker. A request that the retry loop attempts several times counts once, with the result of its last attempt.

## Rationale

No reason was stated. The choice was made when Michael was shown that a count with no reset would trip the breaker on a healthy upstream after failures spread over a long time.

## Alternatives rejected

Tripping on a failure rate over a time window. No reason was stated.

Counting failures without a reset on success. No reason was stated.

## Notes

One success during an outage sets the count back to 0, which delays tripping. The threshold and the open duration are not decided yet.
