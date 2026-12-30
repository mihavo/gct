# ADR-0280: The gate logs one line when it is up

- Status: Accepted
- Date: 2026-12-30
- Component: gateway
- Related: [ADR-0016](0016-graceful-shutdown-in-main-with-an-8-s-limit.md)

## Decision

The gate writes one INFO line once its ports are open. It names the address for clients and, with a `status_server` block, the one for the status, as the system opened them. A gate that doesn't start doesn't write the line.

## Rationale

At the default log level, nothing in the log said that the gate was up or on which port. Without a `port`, the gate picks a random free one, and only the open port knows its number.
