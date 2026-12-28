# ADR-0202: The Gate page shows the settings a route really uses

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, dashboard
- Related: [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md), [ADR-0088](0088-retries-are-set-per-route-with-two-settings.md), [ADR-0098](0098-the-breaker-defaults-to-5-failures-and-30-s-open.md), [ADR-0111](0111-a-zero-breaker-setting-means-the-default-and-a-negative-one-fails-startup.md), [ADR-0152](0152-the-targets-answer-has-result-names-and-no-error-texts.md), [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md)

## Decision

The details of a route show its upstream timeout, retries, retry delay, the failures that open its breaker and how long the breaker stays open. The gate's status gives the values the gate works with, so a setting that isn't in the config shows its default. The status never has the upstream's address.

## Rationale

The defaults are visible nowhere else on a running gate. The address can contain a password, and the status port has no login.

## Alternatives rejected

- Only the breaker's two values, which the page needs anyway. The other three would stay in the config file, as the checker's settings do.
- The gate's own settings as well, such as how long a health answer counts.
