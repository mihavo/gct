# ADR-0104: CI runs gofmt, build, vet and race tests

- Status: Accepted, amended by [ADR-0107](0107-ci-re-runs-every-test-on-every-run.md) (tests run with `-count=1`)
- Date: 2026-12-19
- Component: infra
- Related: [ADR-0099](0099-an-adversarial-test-agent-follows-each-implementation-task.md)

## Decision

A GitHub Actions workflow checks the module in four steps: it fails if `gofmt -l` lists any file, then runs `go build ./...`, `go vet ./...` and `go test -race ./...`. It uses the Go version from `go.mod`.

## Rationale

These are the checks every agent task already runs by hand, and until now nothing ran them when a branch was pushed: the only check on a PR was a secret scan.

## Alternatives rejected

Running only `go test -race`, which lets vet findings and unformatted files through. Adding staticcheck or golangci-lint, which brings a new tool, its config and findings to triage first.

## Notes

`gofmt -l` exits 0 even when it lists files, so the step has to fail on non-empty output.
