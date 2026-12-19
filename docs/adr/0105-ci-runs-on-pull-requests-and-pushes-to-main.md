# ADR-0105: CI runs on pull requests and pushes to main

- Status: Accepted
- Date: 2026-12-19
- Component: infra
- Related: [ADR-0092](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md), [ADR-0104](0104-ci-runs-gofmt-build-vet-and-race-tests.md)

## Decision

The CI workflow runs on every pull request into main and on every push to main.

## Rationale

Every agent PR is checked before review, and main is checked again after each squash-merge, so a merge that breaks main shows up at once.

## Alternatives rejected

Pull requests only, which leaves main to the local run after each merge. Every push to any branch, which also checks agent commits before a PR exists but runs twice for commits on a PR branch.
