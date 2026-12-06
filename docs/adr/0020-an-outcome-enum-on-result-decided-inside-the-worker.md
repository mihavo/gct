# ADR-0020: An `Outcome` enum on `Result`, decided inside the worker

- Status: Accepted
- Date: 2026-10-22
- Component: checker
- Related: [ADR-0021](0021-classify-network-errors-with-net-not-syscall.md), [ADR-0035](0035-outcomeunknownerror-is-the-zero-value-of-outcome.md), [ADR-0036](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md)

## Decision

`Outcome` with `OutcomeOK`, `OutcomeFail`, `OutcomeTimeout`, `OutcomeUnreachable`, `OutcomeInvalid`. The worker sets it; the presenter only prints it.

## Rationale

A malformed URL fails at `NewRequestWithContext` and a dead server fails at `client.Do`. Those are different call sites, so the worker already knows which happened.

## Alternatives rejected

Classifying in the presenter from `errorData`, which re-derives known information.
