# ADR-0131: The gate refuses to start on a checker_url that is not an absolute http URL

- Status: Accepted
- Date: 2026-12-24
- Component: gateway
- Related: [ADR-0083](0083-issuer-url-is-a-base-url.md), [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md), [ADR-0124](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md)

## Decision

Startup fails when `checker_url` is set and is not an absolute `http` or `https` URL with a host. An empty `checker_url` turns health polling off, and a checker that is only down does not stop the gate.

## Rationale

A typo shows up right away.

## Alternatives rejected

Starting anyway and logging that polling failed, because the typo looks the same as a checker that is down and can go unnoticed.
