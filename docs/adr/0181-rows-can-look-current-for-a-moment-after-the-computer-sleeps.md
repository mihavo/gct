# ADR-0181: Rows can look current for a moment after the computer sleeps

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md), [ADR-0172](0172-the-dashboard-asks-at-once-when-its-tab-is-shown-again.md), [ADR-0174](0174-the-dashboard-waits-five-seconds-for-an-answer.md)

## Decision

The dashboard doesn't look for a computer that has just woken up. If its tab was still visible while the computer slept, the rows from before can look current until the next answer.

## Rationale

The clock the ages are measured with stands still during sleep, so the page can't tell that time has passed. The next request corrects it after about two seconds, or after about seven if the checker hangs. It should be rare, because Chrome treats a tab as hidden once the display is off, and the rows are then already marked as old.

## Alternatives rejected

Comparing that clock with the browser's normal one and marking the rows as old when the two drift apart. It adds a rule to the most delicate part of the page, and changing the computer's clock would turn the rows grey too.

## Notes

The two times are worked out from the page's timers, and what Chrome does with the display off comes from its source. Neither was measured with a real sleep.
