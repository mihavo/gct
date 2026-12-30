# ADR-0260: A route prefix starts with a slash

- Status: Accepted
- Date: 2026-12-30
- Component: gateway

## Decision

The gate doesn't start when a route's prefix is empty or doesn't start with `/`. The error names the route. The prefix `/` stays allowed and matches every path that no other route takes.

## Rationale

A prefix without the slash never matches, because every request path starts with one. An empty prefix matches every path that no other route takes, so a forgotten prefix sends those requests to that route without a warning.

## Alternatives rejected

- Refusing only a missing slash. A forgotten prefix would still catch every unmatched request.
- Adding the slash in the gate. The config would say something different from what runs, and a forgotten prefix would still catch everything.
