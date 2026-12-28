# ADR-0200: The Gate page shows the rate limit's rule but no callers

- Status: Accepted
- Date: 2026-12-29
- Component: limiter, dashboard
- Related: [ADR-0049](0049-idle-callers-expire-after-a-full-refill.md), [ADR-0051](0051-the-caller-key-is-the-canonical-unmapped-ip.md), [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md)

## Decision

The first version of the Gate page shows the rate limit as its rule, such as "Burst of 10, then 1 per second". It shows no callers, no IP addresses and no tokens. The gate answers its status without asking Redis.

## Rationale

A list of callers means searching Redis on every refresh and working out the refilled tokens again. Without it, the status also answers when Redis is down, and the status port serves no IP addresses.

## Alternatives rejected

- The callers with their IP addresses and tokens left, as in the mockups.
- Only the number of callers, which needs the same search for one number.
- Nothing about the rate limit, because it is the same for every route.

## Notes

A caller's key disappears once its bucket is full, after 10 s with the demo's settings and 2 s with those of the deploy example. Behind a proxy such as the deploy example's Caddy, all clients count as one caller. Both would have to be settled before a list of callers is useful.
