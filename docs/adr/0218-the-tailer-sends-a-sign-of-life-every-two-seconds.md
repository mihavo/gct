# ADR-0218: The tailer sends a sign of life every two seconds

- Status: Accepted
- Date: 2026-12-29
- Component: tailer, dashboard
- Amends: [ADR-0174](0174-the-dashboard-waits-five-seconds-for-an-answer.md)
- Related: [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md), [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md)

## Decision

The tailer sends a small message with its current time every two seconds, also when there are no lines. A page that gets nothing for five seconds says "Can't reach the tailer", keeps its lines and reconnects.

## Rationale

A tailer that hangs otherwise looks like a quiet system, which is normal. With the tailer's clock, the age of the last line stays right when the browser's clock is wrong.

## Alternatives rejected

- Trusting the browser to report a broken connection. A hanging tailer can look live for minutes.

## Notes

A tailer whose output is blocked still sends the sign of life, so it looks quiet, as [ADR-0214](0214-a-blocked-output-also-holds-back-the-tailer-page.md) says.
