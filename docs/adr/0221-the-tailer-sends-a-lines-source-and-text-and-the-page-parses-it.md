# ADR-0221: The tailer sends a line's source and text, and the page parses it

- Status: Accepted
- Date: 2026-12-29
- Component: tailer, dashboard
- Related: [ADR-0159](0159-the-health-demo-also-checks-the-tailers-output.md), [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md), [ADR-0212](0212-a-page-that-reconnects-gets-the-lines-it-missed.md), [ADR-0218](0218-the-tailer-sends-a-sign-of-life-every-two-seconds.md), [ADR-0220](0220-a-row-on-the-tailer-page-shows-the-time-that-is-in-the-line.md)

## Decision

`GET /lines` on the tailer's port is the stream. Each line has its source, the time the tailer read it and its text as written, without the line break. The page takes the text apart into time, level, message and fields.

```text
event: hello
data: {"run": "0198f3c2", "now": "2026-12-29T14:02:07Z", "sources": ["gate", "checker"]}

id: 0198f3c2-4712
event: line
data: {"source": "gate", "read_at": "2026-12-29T14:02:07.120Z", "text": "2026/12/29 14:02:07 WARN route is unhealthy route=orders"}

event: missing
data: {"lines": 120}

event: alive
data: {"now": "2026-12-29T14:02:09Z"}
```

## Rationale

The tailer stays a program for any log file and knows nothing about levels.

## Alternatives rejected

- The tailer sending time, level, message and fields as well. It would have to know the log formats of the gate and the checker, which belongs to GCT-46.
- The string that is printed, with the source in brackets. A line that itself starts with a bracket could be read wrong.

## Notes

- `hello` comes first on every connection. `run` changes with every start of the tailer, and `sources` has every configured source, also a quiet one.
- The number in `id` goes up by one for every line of a run. To continue, the page asks for `/lines?after=0198f3c2-4712`.
- A text longer than 16 KB is cut, and the line then has `"cut": true`.
- Times are RFC 3339 in UTC. `read_at` is for the age of the last line only, because a row shows the time in the text.
- The tailer's own output keeps its format, with the source in brackets in front.
