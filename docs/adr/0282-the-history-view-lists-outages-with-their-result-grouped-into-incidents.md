# ADR-0282: The History view lists outages with their result, grouped into incidents

- Status: Accepted
- Date: 2026-12-30
- Component: dashboard, checker
- Related: [ADR-0152](0152-the-targets-answer-has-result-names-and-no-error-texts.md), [ADR-0262](0262-an-outage-starts-when-the-target-becomes-unhealthy.md), [ADR-0281](0281-the-history-view-zooms-from-90-days-to-single-probes.md)
- Supersedes: [ADR-0271](0271-the-first-version-of-the-history-has-no-list-of-outages.md)

## Decision

The checker stores the result that made a target unhealthy, such as `TIMEOUT`, with each outage. The History view lists outages as incidents: outages that start within five minutes of the first one belong together. An outage that is still going on is never grouped with a finished one.

## Rationale

It shows which targets failed together, and why.

## Alternatives rejected

- No list of outages, as decided before.
- Storing the result without showing it.

## Notes

When a target recovers while others of the same incident are still unhealthy, its outage moves to an incident of its own.
