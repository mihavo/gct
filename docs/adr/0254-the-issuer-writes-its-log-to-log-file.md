# ADR-0254: The issuer writes its log to `LOG_FILE`

- Status: Accepted
- Date: 2026-12-30
- Component: issuer
- Related: [ADR-0024](0024-the-round-table-prints-to-stdout-not-through-slog.md)

## Decision

`issuer serve` writes its log to the file in `LOG_FILE`, as the gate and the checker do. Without `LOG_FILE` it logs to the terminal. `issuer keygen` and `issuer healthcheck` always use the terminal.

## Rationale

The tailer reads files, so it couldn't follow the issuer. The other two commands are run by a person or by a container's health check, which look at the terminal output.

## Alternatives rejected

- Terminal only, as before.
