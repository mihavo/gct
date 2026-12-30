# ADR-0295: The history answer says from when on history is kept

- Status: Accepted
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0267](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md), [ADR-0286](0286-the-history-answer-has-daily-totals-and-at-most-1-000-outages-per-target.md)
- Amends: [ADR-0284](0284-the-history-tells-a-checker-that-wasnt-running-from-missing-data.md), [ADR-0291](0291-the-history-has-two-json-answers.md)

## Decision

`GET /history` has a field `kept_from`, next to `running`. It is the start of the first UTC day in the answer that the retention time still covers. The page shows the days before it as no data.

## Rationale

Without it, days that were deleted would look like days on which the checker wasn't running.

## Alternatives rejected

Showing those days as "checker not running". The answer stays as it is, but the page would claim something that isn't true.

## Notes

With a retention time of 90 days or more, `kept_from` is the first of the 90 days. It doesn't depend on when the checker recorded for the first time. When the history can't be used, the field is left out like the others.
