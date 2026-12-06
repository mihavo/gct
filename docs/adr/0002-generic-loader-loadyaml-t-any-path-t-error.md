# ADR-0002: Generic loader `LoadYAML[T any](path) (*T, error)`

- Status: Accepted
- Date: 2026-09-20
- Component: infra
- Related: [ADR-0001](0001-one-typed-config-struct-per-component.md), [ADR-0003](0003-yaml-via-github-com-goccy-go-yaml.md), [ADR-0004](0004-one-cmd-name-main-go-per-program.md), [ADR-0008](0008-config-path-from-gate-config-path-falling-back-to-configs.md)

## Decision

One loader shared by all three programs, with the caller naming the type: `config.LoadYAML[config.GateConfig](path)`.

## Rationale

The loader never looks inside `T`, so `any` is the honest constraint. Generics here are "one function with a blank to fill in", which is different from OOP inheritance, and the three config types are unrelated.

## Notes

`T` can't be inferred because it doesn't appear in the arguments, so the type argument is required at the call site.
