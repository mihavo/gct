# ADR-0266: The checker keeps probing when its history can't be stored

- Status: Accepted
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0133](0133-the-health-endpoint-answers-503-when-probe-results-stop.md), [ADR-0252](0252-the-checker-waits-two-seconds-for-its-last-table.md), [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md), [ADR-0264](0264-the-checker-keeps-its-history-in-a-sqlite-file.md)

## Decision

Problems with the history never stop the checker or delay its target probes. If the file can't be opened at the start, the checker logs an error and runs without history until it is restarted, and the dashboard says that the history isn't available. If a write fails later, the checker logs it and goes on, and the time that couldn't be stored is no data.

## Rationale

The gate relies on the checker for health and must not lose it because of the history.

## Alternatives rejected

- Refusing to start without a usable file. A wrong path is noticed at once, but the gate has no health until it is fixed.
- Stopping when a write fails. A full disk would take the health away from the gate.
- Trying again to open the file. It recovers by itself, but adds a state to the checker that has to be tested.

## Notes

The goroutine that keeps the results and the health must not wait for the disk, because a slow disk would then freeze both. The last write when the checker stops needs a time limit, like the last table.
