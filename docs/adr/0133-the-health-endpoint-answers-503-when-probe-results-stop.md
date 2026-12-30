# ADR-0133: The health endpoint answers 503 when probe results stop

- Status: Accepted
- Date: 2026-12-24
- Component: checker
- Related: [ADR-0030](0030-the-scheduler-tracks-which-targets-are-in-flight-not.md), [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md), [ADR-0125](0125-the-max-age-of-a-health-answer-is-three-poll-intervals.md)

## Decision

`GET /health` answers `503 Service Unavailable` with no health in it when no probe result has arrived, for any target, for longer than the probe timeout plus three intervals. Before the first result, the time counts from the checker's start. It answers `200` again after the next result.

## Rationale

The gate treats a 503 as a failed poll, so it forwards after its max age. This covers any cause of a frozen checker and needs no change in the gate.

## Alternatives rejected

- Printing the table in its own goroutine, which fixes only the known cause, a blocked output, and changes the checker's goroutines and shutdown order.
- Accepting it, because the gate could reject a working service, or trust a dead one, until someone restarts the checker.

## Notes

With the compose settings the limit is 16 s, and the gate's max age adds up to 6 s. The checker itself stays frozen. A blocked output delays its stop by about two seconds at most ([ADR-0252](0252-the-checker-waits-two-seconds-for-its-last-table.md)). When as many targets hang as there are workers, results still arrive within the limit, so the other targets can keep an old value for as long as those probes take.

The time is taken when the checker receives a result, not when the probe finished. After a freeze ends, the first result can therefore come from a probe that finished before it, and the endpoint answers `200` with old health until the next probes finish.
