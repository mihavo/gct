# ADR-0011: JSON error responses via `internal/core/json`

- Status: Accepted
- Date: 2026-10-14
- Component: gateway

## Decision

Package `json` with `Write` and `WriteError`, imported in `gate` as `appjson`.

## Rationale

The alias resolves the name clash with `encoding/json`.
