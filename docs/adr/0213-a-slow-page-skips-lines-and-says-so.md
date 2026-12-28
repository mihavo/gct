# ADR-0213: A slow page skips lines and says so

- Status: Accepted
- Date: 2026-12-29
- Component: tailer, dashboard
- Related: [ADR-0057](0057-one-line-channel-and-one-printer-with-streamall-owning-the.md), [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md), [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md), [ADR-0212](0212-a-page-that-reconnects-gets-the-lines-it-missed.md)

## Decision

Each open page reads from the tailer's memory at its own pace. A page that falls more than 2,000 lines behind continues with the oldest line still there and shows how many are missing, with the same row as after a reconnect. The tailer's own output and the other pages never wait for a page.

## Alternatives rejected

- Disconnecting a slow page, which then reconnects and catches up. A browser that is always too slow would keep connecting and disconnecting.
- Skipping lines without saying so. The page would look complete when it isn't.

## Notes

No queue per page is needed. A browser that takes nothing at all must still lose its connection at some point, or its part of the tailer would wait forever.
