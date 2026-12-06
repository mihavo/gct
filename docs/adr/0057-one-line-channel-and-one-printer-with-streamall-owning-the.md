# ADR-0057: One line channel and one printer, with `StreamAll` owning the shutdown order

- Status: Accepted
- Date: 2026-11-19
- Component: tailer
- Related: [ADR-0056](0056-the-tailer-detects-a-rotation-at-eof-by-comparing-the.md), [ADR-0058](0058-the-send-in-stream-is-a-select-with-ctx-done-and-there-is.md)

## Decision

Every `Stream` sends formatted lines on the unbuffered `t.lines`, and `Print` is the only writer to `Out`. `StreamAll` waits for the Streams, closes `t.lines`, then waits for the printer on a second `WaitGroup`, all as plain calls with no defers. `Print` is a plain `range` with no `ctx`.

## Rationale

A channel can only be closed after every sender has stopped, a deferred wait would run after the close and make a sender panic, and `main`'s `Close()` must not race the printer's last write. A `ctx` case in `Print` would let it stop while a sender is still sending.

## Alternatives rejected

A `ctx` case in `Print`, and deferring the sources' wait.
