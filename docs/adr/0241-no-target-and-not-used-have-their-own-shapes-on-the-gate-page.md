# ADR-0241: "No target" and "not used" have their own shapes on the Gate page

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0198](0198-the-gate-page-tells-a-gate-without-a-checker-from-one-that-lost-it.md), [ADR-0199](0199-the-gate-page-says-when-the-checker-has-no-target-for-a-route.md)

## Decision

In the Health column of the Gate page, "no target" has a dashed yellow ring and "not used" a short grey line.

## Rationale

A missing target can be a name that doesn't match the checker's config. A gate without a checker is set up that way on purpose.

## Alternatives rejected

- The same two shapes, both in grey. A name that doesn't match is easier to miss.
- The shape of "unknown" for both. The three cases then differ only by their words.
