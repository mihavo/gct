# ADR-0214: A blocked output also holds back the Tailer page

- Status: Accepted
- Date: 2026-12-29
- Component: tailer, dashboard
- Related: [ADR-0057](0057-one-line-channel-and-one-printer-with-streamall-owning-the.md), [ADR-0058](0058-the-send-in-stream-is-a-select-with-ctx-done-and-there-is.md), [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md), [ADR-0213](0213-a-slow-page-skips-lines-and-says-so.md)

## Decision

The tailer still writes every line to its output before it reads on, and that output never loses a line. While the output is blocked, no page gets new lines.

## Rationale

The output keeps its promise and the tailer's core stays as it is. It is rare: in compose, Docker collects the output.

## Alternatives rejected

- Pages that go on while the output is blocked. The output would need its own waiting line, and with a limit it loses lines, without one the tailer's memory grows.
- The same, with a text on the page that the output is blocked, which is one more state for a rare case.

## Notes

On the page, a blocked output looks like a quiet system. Selecting text in some terminals is enough to block it.
