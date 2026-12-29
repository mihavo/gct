# ADR-0247: A newer gap without a line in between replaces the older one

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0212](0212-a-page-that-reconnects-gets-the-lines-it-missed.md), [ADR-0213](0213-a-slow-page-skips-lines-and-says-so.md), [ADR-0221](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md)

## Decision

If the tailer reports missing lines again before the Tailer page got another line, the newer number replaces the older one in the dashed row.

## Rationale

The connection can break after `missing` and before the next line. The page then continues after the same last line, and the newer number already includes the older gap.

## Alternatives rejected

- Adding the two numbers. The same lines would count twice.
- An id for `missing`, so that a page can continue after the gap. It changes the format in ADR-0221 for a rare case.
