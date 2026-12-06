# ADR-0073: The gate uses `keyfunc` for the key set

- Status: Accepted
- Date: 2026-11-25
- Component: auth
- Related: [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md), [ADR-0076](0076-the-proxy-strips-authorization-and-the-issuer-url-is-a-base.md), [ADR-0077](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md), [ADR-0083](0083-issuer-url-is-a-base-url.md)

## Decision

The gate gets, caches and refreshes the JWKS with `github.com/MicahParks/keyfunc/v3` (`NewDefaultOverrideCtx`) and not its own fetch and cache.

## Rationale

Michael wanted a simpler setup than writing his own fetch and cache. The cost he accepted is that the fetch, cache and refresh loop is not written by hand, which is where much of the concurrency practice would have been.

## Alternatives rejected

A hand-written fetch with a ticker and a map keyed by `kid`.
