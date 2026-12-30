# ADR-0292: A request for exactly the prefix reaches the location as written

- Status: Accepted
- Date: 2026-12-30
- Component: gateway

## Decision

If nothing is left of the path after the route's prefix, the upstream gets the path of `location` unchanged. With the prefix `/users` and `location: http://svc:8081/api/users`, `/users` becomes `/api/users` and `/users/` becomes `/api/users/`. A `location` without a path still gets `/`.

## Rationale

The gate used to add a slash, so both requests became `/api/users/` and `/api/users` couldn't be reached at all. An upstream that tells the two apart answers with a 404 or a redirect.

## Alternatives rejected

- Keeping the added slash and only documenting it.

## Notes

An upstream that wants the slash gets it with a `location` that ends in one.
