# ADR-0198: The Gate page tells a gate without a checker from one that lost it

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, dashboard
- Related: [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md), [ADR-0125](0125-the-max-age-of-a-health-answer-is-three-poll-intervals.md), [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md)

## Decision

The gate's status says whether a `checker_url` is set and whether the checker's last answer is still fresh. Without a `checker_url`, the Gate page says "not used" for the health of every route and shows no warning. When the answer is older than the max age of [ADR-0125](0125-the-max-age-of-a-health-answer-is-three-poll-intervals.md), or none has arrived yet, a yellow strip says "No recent health from the checker. Requests are forwarded" and every route's health is unknown.

## Rationale

A gate without a checker is a valid setup, so nothing is wrong. A lost checker is the reason why an upstream that is down still gets requests.

## Alternatives rejected

- Leaving out the health column and the health step when there is no checker, which is a second layout to build and test.
- "unknown" in both cases without a strip, because a lost checker then looks like a setup without one.
- The strip in both cases, which warns forever about a gate that runs without a checker on purpose.

## Notes

The strip doesn't say that the checker can't be reached. A checker whose results have stopped answers `503`, and the gate treats that as no answer too.
