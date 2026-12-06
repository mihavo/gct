# ADR-0046: The caller key is the IP without the port

- Status: Accepted, amended by [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md) (the key is now the canonical, unmapped IP)
- Date: 2026-10-31
- Component: limiter
- Related: [ADR-0040](0040-limiter-state-lives-only-in-redis.md), [ADR-0043](0043-limit-takes-a-ctx-and-limiter-is-exported.md), [ADR-0044](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md), [ADR-0045](0045-main-owns-the-redis-client.md), [ADR-0052](0052-the-limiter-fails-open-bounded-by-100-ms.md)
- Split into: [ADR-0078](0078-the-limiter-runs-innermost-in-the-chain.md)

## Decision

The key is the host part of `RemoteAddr` (`net.SplitHostPort`); a failure answers 500 with a generic body and logs the cause.

## Rationale

With the port every connection had its own bucket, so a flood never hit the limit.

## Alternatives rejected

The raw `RemoteAddr`.

## Notes

`Unmap` for IPv4-mapped IPv6 was left for later.
