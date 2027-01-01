# ADR-0301: The end of a period of target probes isn't part of it

- Status: Accepted
- Date: 2027-01-01
- Component: checker
- Related: [ADR-0283](0283-single-probes-are-kept-for-24-hours-and-longer-around-a-change-of-health.md)
- Amends: [ADR-0291](0291-the-history-has-two-json-answers.md)

## Decision

In `GET /history/probes`, `from` belongs to the period and `to` doesn't. If both are the same, the answer is `200` with empty lists. When the target isn't in the config and the period is wrong too, the answer is `404`. A missing target is also `404`.

## Rationale

Two periods in a row then never show the same target probe twice.

## Alternatives rejected

Including `to`. The page would have to remove doubled target probes between two periods.
