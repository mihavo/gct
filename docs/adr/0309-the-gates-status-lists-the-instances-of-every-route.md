# ADR-0309: The gate's status lists the instances of every route

- Status: Accepted
- Date: 2027-01-02
- Component: gateway, dashboard
- Related: [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md), [ADR-0208](0208-the-gate-answers-its-status-at-get-routes.md), [ADR-0303](0303-a-route-has-one-location-or-a-list-of-named-instances.md), [ADR-0304](0304-each-upstream-instance-has-its-own-breaker.md)
- Amends: [ADR-0208](0208-the-gate-answers-its-status-at-get-routes.md)

## Decision

In `GET /routes`, every route has a list `instances`, in config order. Each entry has its `name`, `handling`, `reason`, `health` and `breaker`. The route keeps its own `handling`, and no longer has `health` and `breaker`. A route with one location has one entry, with the route's name.

```json
{
  "name": "orders",
  "prefix": "/orders",
  "handling": "forwarded",
  "instances": [
    {
      "name": "orders-a",
      "handling": "turned_away",
      "reason": "unhealthy",
      "health": "unhealthy",
      "breaker": { "state": "closed", "failed_in_a_row": 0 }
    },
    {
      "name": "orders-b",
      "handling": "forwarded",
      "health": "healthy",
      "breaker": { "state": "closed", "failed_in_a_row": 0 }
    }
  ],
  "settings": {}
}
```

## Rationale

The page has one rule for every route.

## Alternatives rejected

A list only for routes with several instances. Nothing that reads today's answer breaks, but the same facts then have two shapes, and every reader needs both.

## Notes

`settings` keeps its fields and is shortened here. Anything else that reads `health` or `breaker` of a route has to change.
