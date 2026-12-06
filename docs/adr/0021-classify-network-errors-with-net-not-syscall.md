# ADR-0021: Classify network errors with `net`, not `syscall`

- Status: Accepted
- Date: 2026-10-22
- Component: checker
- Related: [ADR-0020](0020-an-outcome-enum-on-result-decided-inside-the-worker.md), [ADR-0035](0035-outcomeunknownerror-is-the-zero-value-of-outcome.md), [ADR-0036](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md)

## Decision

Timeout is `errors.Is(err, context.DeadlineExceeded)` or `net.Error.Timeout()`. Unreachable is `*net.OpError` with `Op == "dial"`, which also covers a DNS failure.

## Rationale

`errors.Is(err, syscall.ECONNREFUSED)` fails on Windows. `Errno.Is` there maps only four `oserror` values, and Windows `ECONNREFUSED` is a synthetic `APPLICATION_ERROR` constant.

## Alternatives rejected

`syscall.ECONNREFUSED`, and a build-tagged file per platform.
