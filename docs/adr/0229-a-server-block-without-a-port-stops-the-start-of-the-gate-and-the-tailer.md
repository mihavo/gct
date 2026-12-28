# ADR-0229: A server block without a port stops the start of the gate and the tailer

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, tailer
- Related: [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md), [ADR-0196](0196-the-gate-refuses-to-start-when-it-cant-open-its-status-port.md), [ADR-0215](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md), [ADR-0217](0217-the-tailer-refuses-to-start-when-it-cant-open-its-port.md)

## Decision

A gate whose config has a `status_server` block without a port doesn't start, and neither does a tailer whose `server` block has none. The error names the missing setting.

## Rationale

The block says that something should be served. Without this check, the only sign of the mistake is a dashboard that can't reach the program.

## Notes

The checker still accepts a `server` block with an address but no port, and then serves nothing.
