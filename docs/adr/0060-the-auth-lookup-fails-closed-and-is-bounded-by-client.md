# ADR-0060: The auth lookup fails closed and is bounded by client timeouts

- Status: Accepted
- Date: 2026-11-22
- Component: auth
- Related: [ADR-0059](0059-api-keys-stored-as-a-hashed-redis-string-per-key.md), [ADR-0061](0061-the-identity-goes-upstream-as-x-client-id-and-the-key-never.md), [ADR-0062](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md), [ADR-0079](0079-the-api-key-command-is-renamed-apikey.md)

## Decision

Any Redis error rejects the request (503 for a read or dial timeout, 500 for others). The Redis client has `ReadTimeout` 200 ms, `DialTimeout` 1 s and `MaxRetries` -1. There is no context deadline on the lookup.

## Rationale

Measured in a throwaway test, a context deadline did not shorten an in-flight read and the client `ReadTimeout` did. With default retries a dead Redis took 21.7 s to answer, with retries off and a 1 s dial timeout 5.4 s, because the pool makes 5 dial attempts. Unlike the limiter, which fails open, authentication has to refuse when it cannot decide.

## Alternatives rejected

A per-request context deadline alone, and the default retries.
