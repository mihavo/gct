# ADR-0109: CI checkout keeps no token, and actions stay on major tags

- Status: Accepted
- Date: 2026-12-20
- Component: infra
- Related: [ADR-0104](0104-ci-runs-gofmt-build-vet-and-race-tests.md)

## Decision

The CI checkout step sets `persist-credentials: false`, so the job's token isn't left in `.git/config` for test code to read. The actions stay pinned to major tags such as `@v7`.

## Rationale

Nothing in the job needs git authentication after checkout. Both actions are GitHub's own, so a movable major tag is an accepted risk.

## Alternatives rejected

Also pinning both actions to commit SHAs, which makes every update a manual SHA lookup or needs Dependabot. Leaving the token in place.

## Notes

A later step that pushes or fetches with auth would need its own credentials.
