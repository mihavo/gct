# ADR-0001: One typed config struct per component

- Status: Accepted
- Date: 2026-09-20
- Component: infra
- Related: [ADR-0002](0002-generic-loader-loadyaml-t-any-path-t-error.md), [ADR-0003](0003-yaml-via-github-com-goccy-go-yaml.md), [ADR-0004](0004-one-cmd-name-main-go-per-program.md), [ADR-0008](0008-config-path-from-gate-config-path-falling-back-to-configs.md)

## Decision

`GateConfig`, `CheckerConfig` and `TailerConfig` in `internal/config/types.go`, each mirroring its own YAML file. Shared sections, like `ServerConfig`, are small structs reused as fields.

## Rationale

Typed fields let the compiler catch typos, and the three configs genuinely differ.

## Alternatives rejected

A recursive `map[string]Config`, which failed on `gate.yml` with "sequence was used where mapping is expected" because YAML values can be strings or lists. Also `map[string]any`, which pushes type assertions into every caller and turns typos into silent zero values.
