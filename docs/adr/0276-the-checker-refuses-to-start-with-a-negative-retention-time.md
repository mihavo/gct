# ADR-0276: The checker refuses to start with a negative retention time

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0036](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md), [ADR-0266](0266-the-checker-keeps-probing-when-its-history-cant-be-stored.md), [ADR-0267](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md), [ADR-0275](0275-the-history-settings-are-history-path-and-history-retention-days.md)

## Decision

A negative `history.retention_days` stops the checker at the start, with an error that names the setting. `0` or no value means 90 days.

## Rationale

It is the same rule as for `failure_threshold`, and the mistake is noticed at once.

## Alternatives rejected

Using 90 days and logging a warning. A typo would stay unnoticed, while every other wrong setting stops the start.

## Notes

ADR-0266 is about problems with the file, which never stop the checker. This is a mistake in the config. The gate has no health from this checker until it is fixed.
