# ADR-0217: The tailer refuses to start when it can't open its port

- Status: Accepted
- Date: 2026-12-29
- Component: tailer
- Related: [ADR-0196](0196-the-gate-refuses-to-start-when-it-cant-open-its-status-port.md), [ADR-0215](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md)

## Decision

If the tailer can't open the port of its `server` block at startup, it logs the error and doesn't start. If that server fails later, the tailer logs an error and keeps printing lines. This is the gate's rule for its status port.

## Rationale

A wrong port shows at once.

## Alternatives rejected

- Logging the error and printing without serving. The page would say that it can't reach the tailer while the tailer works.
