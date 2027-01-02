# ADR-0307: A route with an instance out needs attention

- Status: Accepted
- Date: 2027-01-02
- Component: dashboard
- Related: [ADR-0204](0204-routes-move-only-between-two-groups.md), [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md), [ADR-0306](0306-a-route-without-a-usable-instance-answers-503-at-once.md)
- Amends: [ADR-0204](0204-routes-move-only-between-two-groups.md)

## Decision

A route that still forwards requests while one of its instances is out is in the "Needs attention" group of the Gate page's list. Its state stays "Forwarded" and says how many instances are out, such as "Forwarded, 1 of 2 instances out". The header counts only routes that turn requests away.

## Rationale

The state stays true for clients, and a lost instance is seen before the last one fails too.

## Alternatives rejected

- Leaving the route in the "Forwarding" group, with the same words. "Needs attention" keeps meaning that something is wrong for clients, but in a long list a lost instance is easy to miss.
- A fifth state, "Partly forwarded". It can be filtered everywhere, but it needs new values in `GET /routes`, the glossary, the squares and the filters, and the name suggests that some requests are lost.
