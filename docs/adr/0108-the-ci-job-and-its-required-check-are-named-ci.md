# ADR-0108: The CI job and its required check are named ci

- Status: Accepted
- Date: 2026-12-20
- Component: infra
- Related: [ADR-0104](0104-ci-runs-gofmt-build-vet-and-race-tests.md), [ADR-0106](0106-the-ci-check-is-required-to-merge-into-main.md)

## Decision

The CI workflow's job is named `ci`, and the branch-protection rule on main requires the check called `ci`.

## Rationale

Branch protection matches a required check by job name only, so a generic name such as `test` would be satisfied by any later job of that name in any workflow.

## Alternatives rejected

Keeping `test`, which leaves every later job to avoid that name. `go-checks`, which wouldn't fit once the job runs steps that aren't Go.

## Notes

Renaming the job later means updating the branch-protection rule in the same change, or every pull request waits on a check that never reports.
