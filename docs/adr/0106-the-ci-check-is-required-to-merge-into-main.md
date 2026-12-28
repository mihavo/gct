# ADR-0106: The CI check is required to merge into main

- Status: Accepted, amended by [ADR-0170](0170-the-dashboards-ci-job-is-required-and-runs-on-every-pull-request.md) (the dashboard's CI job is required too)
- Date: 2026-12-19
- Component: infra
- Related: [ADR-0094](0094-design-decisions-are-settled-in-conversation-and-linear-holds-only-implementation-tasks.md), [ADR-0104](0104-ci-runs-gofmt-build-vet-and-race-tests.md), [ADR-0105](0105-ci-runs-on-pull-requests-and-pushes-to-main.md)

## Decision

A branch-protection rule on main requires the CI check to pass before a pull request can merge. Admins are exempt, so ADR commits can still be pushed straight to main, and the merge step never passes `--admin` to override the check.

## Rationale

A merge with red or unfinished CI is refused by GitHub rather than caught by convention. A required check also blocks direct pushes that haven't passed it, and enforcing the rule on admins would stop ADRs from being committed straight to main before the work that depends on them.

## Alternatives rejected

Keeping CI informational and checking it by hand before each squash-merge. Enforcing the rule on admins too, which would send every ADR through its own pull request.

## Notes

The rule is set after the workflow has run once, since the check's name has to exist first. It doesn't require branches to be up to date with main or require approving reviews, so squash-merging an older branch still works. The admin exemption means the protection rests on the merge step not overriding it.
