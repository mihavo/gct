# ADR-0086: An upstream timeout answers 504

- Status: Accepted
- Date: 2026-12-06
- Component: gateway
- Related: [ADR-0011](0011-json-error-responses-via-internal-core-json.md), [ADR-0084](0084-each-route-has-its-own-transport-with-a-header-timeout.md), [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md)

## Decision

When the response header timeout fires, the proxy's `ErrorHandler` logs a warning and answers 504 with the JSON error "upstream timed out". Any other upstream failure still answers 502 "service unavailable". An error that is not a `net.Error` is logged as "upstream request failed", and a `net.Error` that is not a timeout is logged as "upstream unreachable".

## Rationale

No reason was stated. Michael accepted 504 and the wording "upstream timed out" when they were proposed.

## Alternatives rejected

Keeping 502 for timeouts, as before the change. No reason was stated.

## Notes

The warning carries the route name, the upstream, the configured timeout and the error, so the log shows which limit fired.

The check is `net.Error.Timeout()` on the error that `ErrorHandler` receives. A dial timeout is also a timeout in that sense and gets 504 as well.

A client that disconnects also reaches `ErrorHandler`, with `context.Canceled`. That case is not handled separately.
