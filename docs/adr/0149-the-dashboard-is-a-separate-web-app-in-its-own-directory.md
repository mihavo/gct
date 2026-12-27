# ADR-0149: The dashboard is a separate web app in its own directory

- Status: Accepted
- Date: 2026-12-27
- Component: dashboard
- Related: [ADR-0023](0023-one-dockerfile-for-all-three-programs.md), [ADR-0122](0122-the-gate-polls-the-checker-for-health-over-http.md)

## Decision

The dashboard is a web app of its own in the `dashboard/` directory. It gets its data from the checker over the network, and none of the Go programs serves its page.

## Alternatives rejected

- The checker serving the page from its own HTTP server. It already holds the data, but the page would be gone whenever the checker is down, and gate data could only be added through the checker.
- A new Go program that serves the page.
- The gate serving the page, which puts an operator tool in the path of client requests.

## Notes

It is one more program to build, configure and document, and the checker needs an endpoint for the data. The shared Dockerfile of ADR-0023 builds only the Go programs, so the dashboard's image is built from its own.
