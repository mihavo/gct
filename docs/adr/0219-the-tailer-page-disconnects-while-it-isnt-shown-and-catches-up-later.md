# ADR-0219: The Tailer page disconnects while it isn't shown and catches up later

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0172](0172-the-dashboard-asks-at-once-when-its-tab-is-shown-again.md), [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md)
- Related: [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md), [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md), [ADR-0212](0212-a-page-that-reconnects-gets-the-lines-it-missed.md)

## Decision

The Tailer page closes its stream while its tab is hidden or another dashboard page is open. When it is shown again, it asks for everything after its last line and says if any lines are missing. The lines from before aren't greyed out.

## Rationale

A browser allows only six connections at a time to one address over all its tabs, and each open stream uses one. A log line is a fact with a time, not a state that can be out of date.

## Alternatives rejected

- Disconnecting only after a minute, which adds a timer and one more case.
- Staying connected. The page works for nobody then, and browsers slow down hidden tabs, so it could fall behind anyway.

## Notes

Six visible Tailer pages in separate windows of one browser still use up its connections.
