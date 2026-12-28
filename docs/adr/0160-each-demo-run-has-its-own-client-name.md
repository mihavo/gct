# ADR-0160: Each demo run has its own client name

- Status: Accepted
- Date: 2026-12-28
- Component: process
- Related: [ADR-0120](0120-a-demo-script-is-tested-by-running-it-against-the-stack.md), [ADR-0159](0159-the-health-demo-also-checks-the-tailers-output.md)

## Decision

`health-demo.sh` and `breaker-demo.sh` create their API key under a client name that is unique to the run, and the cleanup deletes only the keys of that name.

## Rationale

With one fixed name, the cleanup also deletes a key that someone created by hand under it, or one that another run is about to use.

## Alternatives rejected

- One fixed name per script with a warning in the guides.
- Deleting the key itself, because a run that is interrupted before it has read its key doesn't know which one to delete.

## Notes

A run that is killed outright leaves its key in Redis, and the next run no longer removes it. Two runs at once still disturb each other, because both stop and start `orders`.
