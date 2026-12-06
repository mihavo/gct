# ADR-0051: The caller key is the canonical, unmapped IP

- Status: Accepted
- Date: 2026-11-02
- Component: limiter
- Related: [ADR-0040](0040-limiter-state-lives-only-in-redis.md), [ADR-0043](0043-limit-takes-a-ctx-and-limiter-is-exported.md), [ADR-0044](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md), [ADR-0045](0045-main-owns-the-redis-client.md), [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md), [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)
- Amends: [ADR-0046](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md)

## Decision

The key is `netip.ParseAddr(host).Unmap().String()`, and the logs print the same value. IPv6 zones are ignored for now.

## Rationale

`::ffff:10.0.0.1` and `10.0.0.1` are one caller, and different spellings of an IPv6 address are too. A host that is not an IP answers 500.

## Alternatives rejected

The raw host string as the key.
