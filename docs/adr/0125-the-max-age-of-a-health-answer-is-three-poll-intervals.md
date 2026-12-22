# ADR-0125: The max age of a health answer is three poll intervals

- Status: Accepted
- Date: 2026-12-22
- Component: gateway
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md)

## Decision

The gate has one setting for health polling, the poll interval. The max age of the checker's last answer is three times that interval and is not a setting.

## Rationale

The two values can't be set so that they contradict each other.

## Alternatives rejected

- A separate config key for the max age, which needs a startup check that it is longer than the poll interval.
- A fixed constant such as 10 s, because health data expires between polls when the poll interval is that long or longer.

## Notes

The max age can't be tuned on its own. A 2 s poll interval gives 6 s.
