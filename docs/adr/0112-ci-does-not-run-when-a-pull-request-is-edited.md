# ADR-0112: CI does not run when a pull request is edited

- Status: Accepted
- Date: 2026-12-20
- Component: infra
- Related: [ADR-0105](0105-ci-runs-on-pull-requests-and-pushes-to-main.md), [ADR-0106](0106-the-ci-check-is-required-to-merge-into-main.md)

## Decision

The CI workflow's pull request trigger keeps its default types (opened, synchronize, reopened). A pull request retargeted to main gets no run until its next push, or a close and reopen.

## Rationale

The required check blocks the merge until a run reports, so a retargeted pull request can't merge unchecked. Agent pull requests target main from the start.

## Alternatives rejected

Adding the `edited` type, which re-runs the whole suite on every title or description edit.
