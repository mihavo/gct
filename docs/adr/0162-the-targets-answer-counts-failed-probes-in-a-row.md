# ADR-0162: The targets answer counts failed probes in a row

- Status: Accepted
- Date: 2026-12-28
- Component: checker, dashboard
- Amends: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md)
- Related: [ADR-0138](0138-a-targets-health-is-unknown-until-probes-settle-it.md)

## Decision

For each target, `GET /targets` also gives how many target probes have failed in a row, and once for all targets it gives the failure threshold. The dashboard shows both.

## Rationale

The count explains why a target whose latest target probe failed can still be healthy.

## Alternatives rejected

- The expected status next to the received one.
- The time to the next target probe. At an interval of two seconds it would nearly always say "now", and the checker has no fixed time to give, because it skips a target whose probe is still running.
- The checker's interval, timeout and number of workers, which are in its config file.

## Notes

The mockups show all three rejected items, so the dashboard leaves them out. A `FAIL` shows the status the target answered with, and the one it should have answered with is only in the config and the checker's table.
