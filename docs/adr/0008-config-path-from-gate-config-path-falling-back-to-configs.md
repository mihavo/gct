# ADR-0008: Config path from `GATE_CONFIG_PATH`, falling back to `./configs/gate.yml`

- Status: Accepted
- Date: 2026-10-05
- Component: gateway
- Related: [ADR-0001](0001-one-typed-config-struct-per-component.md), [ADR-0002](0002-generic-loader-loadyaml-t-any-path-t-error.md), [ADR-0003](0003-yaml-via-github-com-goccy-go-yaml.md), [ADR-0004](0004-one-cmd-name-main-go-per-program.md)

## Decision

`os.LookupEnv`, so the fallback applies only when the variable is unset. A wrong path fails at startup with the path in the error.

## Rationale

The compose demo needs a different config without changing the local one. Michael chose an environment variable over a flag.

## Notes

Against the guide's "configuration is explicit" rule: the configuration itself is still a file mapped onto a struct. The variable only chooses which file to load, and it's visible in `compose.yaml`. A flag would make that choice more explicit, and the trade-off is still open if he wants to revisit it.
