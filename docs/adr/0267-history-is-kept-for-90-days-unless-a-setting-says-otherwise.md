# ADR-0267: History is kept for 90 days unless a setting says otherwise

- Status: Accepted, amended by [ADR-0298](0298-old-history-is-deleted-only-after-an-hour-of-undisturbed-running.md) (when old history is deleted)
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0264](0264-the-checker-keeps-its-history-in-a-sqlite-file.md), [ADR-0269](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md)

## Decision

The checker deletes history that is older than the time in a setting, which is 90 days by default.

## Rationale

Whoever runs the checker can decide how long the history is kept.

## Alternatives rejected

- Always 90 days, without a setting.
- Keeping everything. The file would grow without a limit.

## Notes

The page shows at most 90 days, so a longer time changes nothing there. With a shorter one, the oldest bars have no data. A target that changes its health all the time can fill the file faster: at an interval of 2 s and a threshold of 1, that is up to 43,200 changes a day.
