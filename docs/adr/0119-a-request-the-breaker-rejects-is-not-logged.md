# ADR-0119: A request the breaker rejects is not logged

- Status: Accepted
- Date: 2026-12-21
- Component: gateway
- Related: [ADR-0086](0086-an-upstream-timeout-answers-504.md), [ADR-0113](0113-an-open-breaker-answers-503-with-retry-after.md), [ADR-0114](0114-the-breaker-reports-state-changes-through-a-callback.md)

## Decision

When the breaker rejects a request, `ErrorHandler` answers 503 with `Retry-After` and writes no log line. ADR-0086's "upstream request failed" log does not apply, because no upstream request was made.

## Rationale

The Warn line for the change to open already marks when rejections start, and a line per rejected request would flood the log while a route is open.

## Alternatives rejected

Logging each rejection at Debug. Logging each rejection at Warn.
