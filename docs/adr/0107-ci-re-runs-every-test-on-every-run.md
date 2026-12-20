# ADR-0107: CI re-runs every test on every run

- Status: Accepted
- Date: 2026-12-20
- Component: infra
- Amends: [ADR-0104](0104-ci-runs-gofmt-build-vet-and-race-tests.md)

## Decision

The CI test step runs `go test -race -count=1 ./...`, so no test result comes from Go's test cache.

## Rationale

`actions/setup-go` restores Go's build cache between runs, and a cached pass is reused for any package whose inputs haven't changed. An intermittent race in such a package would then never get a fresh run under `-race`.

## Alternatives rejected

Turning off setup-go's cache, which also re-downloads modules and rebuilds everything on each run. Keeping cached results, which hides a flaky race in unchanged code.

## Notes

The module and build caches stay on, so only test time grows.
