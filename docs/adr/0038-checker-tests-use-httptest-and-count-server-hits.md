# ADR-0038: Checker tests use `httptest` and count server hits

- Status: Accepted
- Date: 2026-10-26
- Component: checker

## Decision

`checker_test.go` drives `Check` through the channels directly and runs `Schedule` against `httptest` servers. It cannot read the gatherer's rows, because they go to `os.Stdout`.

## Rationale

The project has no dummy backends in Go code, and an injected `io.Writer` for the gatherer was left for later.
