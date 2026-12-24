# ADR-0130: The checker's health endpoint has no auth and stays on the internal network

- Status: Accepted, amended by [ADR-0139](0139-the-health-answer-names-each-targets-state.md) (the answer names each target's state, which can also be unknown)
- Date: 2026-12-22
- Component: checker, infra
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md)

## Decision

The checker's health endpoint answers anyone who can reach it, and compose does not publish its port. The answer has only target names and whether each is healthy, with no URLs or error texts.

## Rationale

The gate doesn't need the issuer to learn health.

## Alternatives rejected

- A Bearer token from the issuer, which makes health depend on the issuer, gives the gate its own API key and token refresh, and puts key set code in the checker.
- A shared secret in both configs, which adds a second kind of credential that has to be kept out of the committed config and changed in two places.

## Notes

Safety depends on the network. A deployment that exposes the port leaks service names and status.
