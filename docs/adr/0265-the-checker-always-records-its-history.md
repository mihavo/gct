# ADR-0265: The checker always records its history

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0264](0264-the-checker-keeps-its-history-in-a-sqlite-file.md), [ADR-0266](0266-the-checker-keeps-probing-when-its-history-cant-be-stored.md)

## Decision

The checker records history without being told to. `history.path` in its config sets the file, and without it a default path is used. There is no setting that turns the history off.

## Rationale

Nobody has to know about the setting to have a history.

## Alternatives rejected

Recording only when the config has a path, the way `server.port` turns on the endpoints. Existing configs would write no new file, but the page would need a state for a history that isn't turned on.

## Notes

After an update, every checker writes a new file. In a container without a volume, the history is lost when the container is replaced, so the demo gets a volume. Two checkers started in the same directory need different paths.
