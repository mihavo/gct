# ADR-0205: The Gate page draws the request path in five steps

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md), [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md), [ADR-0197](0197-the-gate-page-says-testing-for-every-half-open-breaker.md), [ADR-0198](0198-the-gate-page-tells-a-gate-without-a-checker-from-one-that-lost-it.md), [ADR-0201](0201-the-gate-page-has-no-warning-for-a-lost-redis-or-issuer.md)

## Decision

The details of a route show the path of a request in five steps: rate limit, route, health, breaker and upstream. The step where requests stop is marked, and the steps after it are shown as not reached. The rate limit step is always neutral.

## Rationale

The order shows that health is looked at before the breaker, so the breaker of an unhealthy route isn't used.

## Alternatives rejected

- Only health, breaker and upstream, the steps that can differ between routes.
- No drawing, only the values of health and breaker.

## Notes

The rate limit depends on the caller, so the page can't say whether a request passes it. The token check comes before all five steps and isn't drawn. On a gate without a checker, the health step says "not used" and is neutral too.
