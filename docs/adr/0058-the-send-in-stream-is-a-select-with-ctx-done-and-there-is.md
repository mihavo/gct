# ADR-0058: The send in `Stream` is a `select` with `ctx.Done()`, and there is no timeout on `printer.Wait()`

- Status: Accepted
- Date: 2026-11-19
- Component: tailer
- Related: [ADR-0056](0056-the-tailer-detects-a-rotation-at-eof-by-comparing-the.md), [ADR-0057](0057-one-line-channel-and-one-printer-with-streamall-owning-the.md)

## Decision

A `Stream` blocked on the send leaves when `ctx` is cancelled. `StreamAll` still waits for the printer with no timeout, so a printer stuck in `Write` makes shutdown hang.

## Rationale

The guard stops a slow printer from delaying shutdown by one send per Stream. Go cannot interrupt a blocked `Write` on `os.Stdout` (`SetWriteDeadline` works on pipes and sockets, not regular files). Claude recommended leaving the stuck case alone, and Michael's own reason was not stated.

## Alternatives rejected

For now: a timeout around `printer.Wait()` and a buffered channel.
