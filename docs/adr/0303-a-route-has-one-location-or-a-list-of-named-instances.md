# ADR-0303: A route has one location or a list of named instances

- Status: Accepted
- Date: 2027-01-02
- Component: gateway
- Related: [ADR-0123](0123-an-unhealthy-upstream-gets-503-without-being-called.md), [ADR-0127](0127-a-route-finds-its-health-target-by-name.md)
- Amends: [ADR-0127](0127-a-route-finds-its-health-target-by-name.md)

## Decision

A route in the gate's config has either `location`, as before, or `instances`, a list in which each entry has a `name` and a `location`. The gate uses the health of the checker target whose name equals the instance's name.

## Rationale

Existing configs keep working, and a name stays with its address when the list is reordered.

## Alternatives rejected

- A plain list of addresses, with names made from the position. Reordering or removing a line would change which checker target and which history an address belongs to, without any error.
- Always a list, without `location`. There is only one form, but every existing config has to be rewritten.

## Notes

A route with both settings, or with neither, is an error at the start. A route with `location` still finds its health by the route's own name.
