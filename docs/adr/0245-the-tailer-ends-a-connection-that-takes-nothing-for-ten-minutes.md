# ADR-0245: The tailer ends a connection that takes nothing for ten minutes

- Status: Accepted
- Date: 2026-12-29
- Component: tailer
- Related: [ADR-0213](0213-a-slow-page-skips-lines-and-says-so.md), [ADR-0218](0218-the-tailer-sends-a-sign-of-life-every-two-seconds.md)

## Decision

The tailer ends a page's connection when no data can be sent on it for 10 minutes. The limit was one minute.

## Rationale

ADR-0213 keeps a slow page connected. The operating system reports progress only in large steps, about 512 KB on macOS, so a page that read 4 KB a second looked stuck for up to 129 seconds. A page that takes nothing holds up nobody and costs little memory.

## Alternatives rejected

- One minute, which also ends slow pages that still read.
- Five minutes. It ends stuck pages sooner, but a page has to read about twice as fast to stay connected.

## Notes

On macOS, a page that reads less than about 1 KB a second can still lose its connection. This is calculated from the size of a step, not measured. Linux wasn't measured and may report progress in larger steps.
