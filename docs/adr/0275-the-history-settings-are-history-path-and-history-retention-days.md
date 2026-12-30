# ADR-0275: The history settings are `history.path` and `history.retention_days`

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0264](0264-the-checker-keeps-its-history-in-a-sqlite-file.md), [ADR-0265](0265-the-checker-always-records-its-history.md), [ADR-0267](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md)

## Decision

The checker's config has a `history` block. `path` is the SQLite file, by default `./checker-history.db` in the directory the checker starts in. `retention_days` is a whole number of days, 90 by default.

## Rationale

A number of days is easy to read.

## Alternatives rejected

`history.retention` as a duration, like `interval` and `timeout`. Go durations have no days, so 90 days would have to be written as `2160h`.

## Notes

`retention_days` is the only setting of the checker that carries its unit in its name.
