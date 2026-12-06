# ADR-0056: The tailer detects a rotation at EOF by comparing the handle with the path

- Status: Accepted
- Date: 2026-11-19
- Component: tailer
- Related: [ADR-0057](0057-one-line-channel-and-one-printer-with-streamall-owning-the.md), [ADR-0058](0058-the-send-in-stream-is-a-select-with-ctx-done-and-there-is.md)

## Decision

At EOF, in both the clean case and the half-line case, `reopenIfRotated` compares `File.Stat` on the open handle with `os.Stat` on the path using `os.SameFile`. A missing path is treated as "look again on the next poll". On a mismatch the tailer opens the new file, reads it from the start, closes the old one and replaces the slot at `idx`.

## Rationale

Each `Stream` goroutine holds its own `idx` into `t.files` and `t.readers`, so removing an element would shift the others. A source stuck on a half line never reaches the clean EOF case. Seeking to the end of the new file would lose lines written between the rotation and the check.

## Alternatives rejected

Removing the slot, checking only at clean EOF, and seeking to the end. Copytruncate rotation (same inode, smaller file) is not handled.
