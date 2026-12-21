# ADR-0118: Only a canceled request context makes an error ignored

- Status: Accepted
- Date: 2026-12-21
- Component: gateway
- Related: [ADR-0095](0095-the-breaker-counts-transport-errors-and-503-as-failures.md), [ADR-0096](0096-a-client-disconnect-is-an-ignored-breaker-result.md)

## Decision

The breaker transport treats a transport error as ignored only when `errors.Is(r.Context().Err(), context.Canceled)`. Any other transport error is a failure, including one whose request context ended with `context.DeadlineExceeded`.

## Alternatives rejected

Treating any non-nil `r.Context().Err()` as ignored, which counts a context deadline the same as a client disconnect.

## Notes

Nothing in the gate puts a deadline on the request context today. The upstream timeout is the transport's `ResponseHeaderTimeout`, so this decision changes no current behaviour. It keeps a later per-request deadline from hiding a slow upstream from the breaker.
