# ADR-0182: The checker and the gate keep different time zones in the demo

- Status: Accepted
- Date: 2026-12-28
- Component: checker, gateway, infra
- Related: [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0159](0159-the-health-demo-also-checks-the-tailers-output.md), [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md)

## Decision

In the compose demo, the checker's table stays in Athens time and the gate's log in UTC. The health demo's guide says so, because the tailer shows both next to each other.

## Alternatives rejected

- Athens time for both, which needs the time zone import of ADR-0026 in the gate too.
- UTC for both, after which the checker's table no longer matches the user's own clock or the dashboard.

## Notes

The same moment looks two hours apart in winter and three in summer. A host with its own `TZ` changes the checker's times only. The health demo's script can't compare the times of the two programs.
