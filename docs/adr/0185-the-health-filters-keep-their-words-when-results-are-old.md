# ADR-0185: The health filters keep their words when results are old

- Status: Accepted
- Date: 2026-12-28
- Component: dashboard
- Related: [ADR-0165](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md), [ADR-0180](0180-the-banner-says-the-date-with-the-time-results-stopped.md)

## Decision

When results are old, a health filter still says "9 unhealthy", and only its shape turns grey. A screen reader gets "9 were unhealthy".

## Rationale

A filter is a button and not a statement about now. The banner, the header and the grey shapes already say that the results are old, and the filters don't change their width.

## Alternatives rejected

- "9 were unhealthy" for everyone, like the header.
