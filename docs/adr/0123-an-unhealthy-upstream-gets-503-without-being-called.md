# ADR-0123: A request for an unhealthy upstream gets 503 without calling it

- Status: Accepted
- Date: 2026-12-22
- Component: gateway
- Related: [ADR-0113](0113-an-open-breaker-answers-503-with-retry-after.md), [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md)

## Decision

When the checker reports a route's upstream as unhealthy, the gate answers a request for that route with `503 Service Unavailable` and does not call the upstream.

## Rationale

Clients don't wait for upstream timeouts before the breaker opens.

## Alternatives rejected

Only logging the health change and forwarding every request, which changes nothing for clients until a route can have several instances. Several instances per route now, which is a much bigger feature with its own config, rotation and breaker questions.

## Notes

Each route has one location today, so there is no other instance to pick. Load balancing across instances (GCT-37, GCT-38) will revisit this. A wrong probe setting in the checker, such as a bad `expected_status`, blocks a route whose upstream works.
