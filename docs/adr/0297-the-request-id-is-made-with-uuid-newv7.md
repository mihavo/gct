# ADR-0297: The request ID is made with `uuid.NewV7()`

- Status: Accepted
- Date: 2026-12-30
- Component: gateway
- Amends: [ADR-0014](0014-request-id-is-a-stdlib-uuid-new-v7-carried-in-the-request.md)
- Related: [ADR-0293](0293-every-answer-of-the-gate-carries-its-request-id.md)

## Decision

The gate makes the request ID with `uuid.NewV7()` instead of `uuid.New()`.

## Rationale

ADR-0014 chose version 7 because its IDs sort by time, but `uuid.New()` makes version 4. The IDs are now in every answer, so they should be what was decided before clients see them.

## Notes

A version 7 ID contains the time of the request in milliseconds.
