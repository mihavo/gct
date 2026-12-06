# ADR-0084: Each route has its own transport with a response header timeout

- Status: Accepted
- Date: 2026-12-06
- Component: gateway
- Related: [ADR-0013](0013-one-httputil-reverseproxy-per-route-built-at-startup-using.md), [ADR-0085](0085-a-route-without-a-timeout-gets-10-s.md)

## Decision

Each route's `httputil.ReverseProxy` gets its own `*http.Transport`, cloned from `http.DefaultTransport`, with `ResponseHeaderTimeout` set from the route's `proxy_upstream_timeout` field in `RoutesConfig`. If `http.DefaultTransport` is not an `*http.Transport`, `buildProxy` returns an error and the gateway does not start.

## Rationale

ENG-32 asks for a timeout per upstream, so the value lives on the route and not on the server config. Michael chose the transport option over the context deadline after both were compared. He gave no reason of his own for that choice.

## Alternatives rejected

A context deadline set on `pr.Out` in `Rewrite`. No reason was stated.

A bare `&http.Transport{}` with only the timeout set. It drops the defaults of `http.DefaultTransport`, including the dial timeout, so the clone replaced it.

## Notes

The timeout covers the wait for response headers only. A slow response body is not limited. The dial timeout is the 30 s of the default transport.

Each route has its own connection pool.

Tracked in ENG-32.
