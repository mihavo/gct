# ADR-0296: The history answer has at most 1,000 times without data per target

- Status: Accepted
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md), [ADR-0285](0285-the-page-works-out-uptime-bars-and-incidents.md), [ADR-0291](0291-the-history-has-two-json-answers.md)
- Amends: [ADR-0286](0286-the-history-answer-has-daily-totals-and-at-most-1-000-outages-per-target.md)

## Decision

The checker sends the newest 1,000 entries of `no_data` for each target, like the newest 1,000 outages. `complete_from` is the time from which both lists are complete.

## Rationale

A checker with too few workers can miss the limit for a gap thousands of times a day. The answer must stay small then too.

## Alternatives rejected

No limit. Every gap could be shown, but one overloaded checker would slow the page down.

## Notes

Day bars and uptime stay exact, because they come from the healthy and unhealthy time of each day. `running` has no limit.
