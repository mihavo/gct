# ADR-0152: The targets answer has result names and no error texts

- Status: Accepted
- Date: 2026-12-27
- Component: checker, dashboard
- Related: [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md)

## Decision

`GET /targets` names the result of each target probe, such as `TIMEOUT` or `UNREACHABLE`, and gives the status code when the target answered. It has no target URLs and no error texts, and like `GET /health` it has no auth.

## Rationale

An error text contains the target's address, and the endpoint answers anyone who can reach it. The result names already tell the main causes apart.

## Alternatives rejected

Including the error text, which saves a look in the checker's log but gives internal addresses to every container that can reach the checker.

## Notes

The exact error is only in the checker's table.
