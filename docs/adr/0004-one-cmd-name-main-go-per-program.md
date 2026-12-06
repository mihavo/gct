# ADR-0004: One `cmd/<name>/main.go` per program

- Status: Accepted
- Date: 2026-09-20
- Component: infra
- Related: [ADR-0001](0001-one-typed-config-struct-per-component.md), [ADR-0002](0002-generic-loader-loadyaml-t-any-path-t-error.md), [ADR-0003](0003-yaml-via-github-com-goccy-go-yaml.md), [ADR-0008](0008-config-path-from-gate-config-path-falling-back-to-configs.md)

## Rationale

Each `main` package needs its own directory, and this lets `go run ./cmd/gate` work.
