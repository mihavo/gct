# ADR-0035: `OutcomeUnknownError` is the zero value of `Outcome`

- Status: Accepted
- Date: 2026-10-26
- Component: checker
- Related: [ADR-0020](0020-an-outcome-enum-on-result-decided-inside-the-worker.md), [ADR-0021](0021-classify-network-errors-with-net-not-syscall.md), [ADR-0036](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md)

## Decision

The enum starts with `OutcomeUnknownError`, and the worker's error `switch` has a `default` that returns it. The presenter shows it as `ERROR` in bold red.

## Rationale

A `Result` with no outcome set now reads as an error and not as healthy. All three constructors set an outcome today, so this guards the next one (a TCP check, a test fixture).

## Alternatives rejected

Keeping `OutcomeOK` as zero and relying on every constructor to set the field.
