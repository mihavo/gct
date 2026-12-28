# ADR-0170: The dashboard's CI job is required and runs on every pull request

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard, infra
- Amends: [ADR-0106](0106-the-ci-check-is-required-to-merge-into-main.md), [ADR-0158](0158-the-dashboard-has-its-own-ci-job.md)
- Related: [ADR-0105](0105-ci-runs-on-pull-requests-and-pushes-to-main.md), [ADR-0108](0108-the-ci-job-and-its-required-check-are-named-ci.md)

## Decision

The dashboard's CI job has to pass before a pull request can merge into main, like the `ci` job. It runs on every pull request, also on one that doesn't touch the dashboard.

## Rationale

A pull request that breaks the dashboard can't be merged. GitHub waits for a required check on every pull request, so if the job didn't start for some of them, those could never merge.

## Alternatives rejected

A job that only reports its result, which has to be checked by hand before each merge.

## Notes

The rule is changed after the job has run once, since the check's name has to exist first. Pull requests that were opened before that need the job on their branch before they can merge. Renaming the job later means changing the rule with it.
