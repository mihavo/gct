# ADR-0074: The gate refuses to start when the first key set fetch fails

- Status: Accepted
- Date: 2026-11-25
- Component: auth
- Related: [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0073](0073-the-gate-uses-keyfunc-for-the-key-set.md), [ADR-0075](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md), [ADR-0076](0076-the-proxy-strips-authorization-and-the-issuer-url-is-a-base.md), [ADR-0077](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md), [ADR-0083](0083-issuer-url-is-a-base-url.md)

## Decision

`NoErrorReturnFirstHTTPReq` is false, so `NewGate` returns the error and `main` exits. The context passed in is the signal context, so the refresh goroutine ends on shutdown.

## Rationale

A gate that cannot validate tokens is better off failing loudly at startup than answering 401 to everyone. The library default would have started with an empty set.

## Alternatives rejected

Starting anyway and returning 401 until the first refresh. Compose has to start the issuer first (ENG-81).
