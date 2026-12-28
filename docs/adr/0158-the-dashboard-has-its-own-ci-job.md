# ADR-0158: The dashboard has its own CI job

- Status: Accepted, amended by [ADR-0170](0170-the-dashboards-ci-job-is-required-and-runs-on-every-pull-request.md) (the job is required to merge)
- Date: 2026-12-27
- Component: dashboard, infra
- Related: [ADR-0104](0104-ci-runs-gofmt-build-vet-and-race-tests.md), [ADR-0106](0106-the-ci-check-is-required-to-merge-into-main.md), [ADR-0108](0108-the-ci-job-and-its-required-check-are-named-ci.md), [ADR-0155](0155-the-dashboard-is-built-with-vite-react-and-hono.md)

## Decision

The dashboard's checks run in a CI job of their own, next to the `ci` job that checks the Go module.

## Notes

The branch-protection rule requires only the check called `ci`, so a failing dashboard job doesn't block a merge unless the rule changes.
