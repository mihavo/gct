# ADR-0018: `Target` is a type alias for `config.TargetConfig`

- Status: Accepted
- Date: 2026-10-20
- Component: checker

## Decision

`type Target = config.TargetConfig`, with the `=`.

## Rationale

`Target` will never carry a method, and the alias makes `Config.Targets` usable as `[]Target` with no conversion. A defined type needs an element-by-element loop, because `[]Target` and `[]config.TargetConfig` are distinct types with no conversion rule.

## Alternatives rejected

`type Target config.TargetConfig`, and the embedding wrapper that came before it.
