# ADR-0077: The compose demo proves the refresh pickup and the shutdown

- Status: Accepted
- Date: 2026-11-25
- Component: auth, infra
- Related: [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0073](0073-the-gate-uses-keyfunc-for-the-key-set.md), [ADR-0074](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md), [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md), [ADR-0076](0076-the-proxy-strips-authorization-and-the-issuer-url-is-a-base.md), [ADR-0083](0083-issuer-url-is-a-base-url.md)

## Decision

No unit test for "a key added to the set is accepted after a refresh" or "the refresh goroutine ends on shutdown". ENG-81 shows both.

## Rationale

The interval is in whole minutes, so a test would wait a minute or need a `Duration` in the config. Michael judged the demo enough.

## Alternatives rejected

A `Duration` refresh setting just for tests.
