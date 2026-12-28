# ADR-0209: The Gate page treats old data like the Checker page and drops the countdown

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0150](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md), [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0172](0172-the-dashboard-asks-at-once-when-its-tab-is-shown-again.md), [ADR-0174](0174-the-dashboard-waits-five-seconds-for-an-answer.md), [ADR-0180](0180-the-banner-says-the-date-with-the-time-results-stopped.md), [ADR-0185](0185-the-health-filters-keep-their-words-when-results-are-old.md), [ADR-0186](0186-all-squares-have-the-same-clear-outline-when-results-are-old.md), [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md)

## Decision

The Gate page follows the Checker page's rules for asking and for old data: a request every two seconds, none while the tab is hidden, "Can't reach the gate" after five seconds without an answer, the last rows in grey with the words in the past, and a banner with the date and the time. While the data is old, an open breaker shows when it opened but no time left.

## Rationale

Nothing on the page pretends to know what happened since the last answer. A gate that was restarted has all its breakers closed again.

## Alternatives rejected

- A grey countdown that has stopped, as in the mockups. "18s left" reads as if 18 seconds were still to go.
- No old rows at all, only "Can't reach the gate", which hides what someone was reading.

## Notes

The time in the banner is the gate's `now` from its last answer, because the gate has no stale state of its own.
