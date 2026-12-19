# ADR-0095: The breaker counts transport errors and 503 as failures

- Status: Accepted
- Date: 2026-12-19
- Component: gateway
- Related: [ADR-0084](0084-each-route-has-its-own-transport-with-a-header-timeout.md), [ADR-0087](0087-retry-get-and-head-on-refused-connections-only.md), [ADR-0089](0089-the-breaker-trips-on-consecutive-failures.md)

## Decision

The circuit breaker counts a request as failed when the route's transport returns an error, a response header timeout included, or when the upstream answers 503. Every other answer counts as a success, other 5xx statuses included, and the set of statuses is fixed for all routes.

## Rationale

A 503 is the status an upstream sends on purpose to say it cannot serve right now, which is the condition the breaker acts on. A 500 usually comes from one endpoint or one input while the upstream is up and answering quickly, and opening the breaker on it would refuse the route's working requests too. A 502 or 504 from an upstream often means one backend behind the upstream's own proxy is down, so it could open the breaker for the whole route over one broken path.

## Alternatives rejected

Counting transport errors only.

Counting transport errors and the 502, 503 and 504 statuses.

A set of statuses configurable per route. A fixed set is simpler to test and explain, and per-route settings belong with the breaker's threshold and open duration.

## Notes

A 5xx answer arrives from `RoundTrip` as a response with a nil error, so the breaker has to check `res.StatusCode` next to the error.

This record leaves out one transport error. A client that leaves before the upstream answers makes the transport return `context.Canceled`, either from the inner transport or from the retry wait, and whether that result counts is not decided yet.

Tracked in ENG-34.
