# ADR-0264: The checker keeps its history in a SQLite file

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0261](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md), [ADR-0263](0263-time-in-which-a-target-wasnt-watched-is-no-data.md)

## Decision

The checker stores its history in one local SQLite file, through a driver written in pure Go.

## Rationale

SQLite survives a crash in the middle of a write, and updating or deleting old entries is one statement. The image is built without cgo, so the driver can't need it.

## Alternatives rejected

- An append-only text file. It needs only the standard library, but half-written lines, removing old entries and repeated marks would have to be handled and tested by hand.
- Redis. The checker needs no other service today, and it should keep watching when Redis is what is down.

## Notes

The driver is a large new dependency. SQLite can keep extra files next to the main one while it is open, so the whole directory belongs on a volume.
