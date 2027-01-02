# ADR-0305: A retry goes to another instance at once

- Status: Accepted
- Date: 2027-01-02
- Component: gateway
- Related: [ADR-0087](0087-retry-get-and-head-on-refused-connections-only.md), [ADR-0088](0088-retries-are-set-per-route-with-two-settings.md), [ADR-0303](0303-a-route-has-one-location-or-a-list-of-named-instances.md), [ADR-0304](0304-each-upstream-instance-has-its-own-breaker.md)
- Amends: [ADR-0088](0088-retries-are-set-per-route-with-two-settings.md)

## Decision

When an instance refuses the connection, the gate sends the retry to the next usable instance of the route without waiting. It waits as before only when no other instance is left to try. Which requests are retried, and how often, stays as it is.

## Rationale

Until the checker notices that an instance crashed, requests still go to it. A `GET` or `HEAD` request then hardly notices the crash.

## Alternatives rejected

- Also retrying `POST` and other methods. A refused connection means that the instance never got the request, but it changes [ADR-0087](0087-retry-get-and-head-on-refused-connections-only.md), and the gate has to prove that none of the request's body was used up.
- Retrying at the same instance. It is the smallest change, but every request that gets the crashed instance fails although another one works.
