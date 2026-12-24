# ADR-0126: A target is unhealthy after a set number of failed probes in a row, 2 by default

- Status: Accepted, amended by [ADR-0138](0138-a-targets-health-is-unknown-until-probes-settle-it.md) (health is unknown until the first good probe or enough failed ones)
- Date: 2026-12-22
- Component: checker
- Related: [ADR-0020](0020-an-outcome-enum-on-result-decided-inside-the-worker.md), [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md)

## Decision

The checker reports a target as unhealthy after a configured number of failed probes in a row, 2 when the setting is absent. Every outcome except `OutcomeOK` is a failed probe, and one good probe makes the target healthy again.

## Rationale

One unlucky probe never blocks a working service, and each deployment can tune the number.

## Alternatives rejected

- Always 2 in a row, because a deployment with a long probe interval can't lower it to react faster.
- One failure, because one dropped connection gives clients 503 for a few seconds on a service that works.

## Notes

A hanging target takes longer to count than one that refuses connections, because each probe waits the full timeout.
