# ADR-0268: History belongs to a target's name

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0187](0187-the-checker-refuses-a-target-without-a-name.md), [ADR-0258](0258-the-checker-refuses-control-characters-in-target-names.md), [ADR-0267](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md)

## Decision

The history is stored under the target's name. A target with a new URL and the same name continues its history. A target that is removed from the config is no longer shown, and its history stays until it is too old. If the name returns before that, so does its history.

## Alternatives rejected

- Starting over when the URL changes. Moving a service to another port, or correcting its URL, would remove its past.
- Deleting the history of a removed target. One restart without the target would lose all of it.

## Notes

A renamed target starts without history. A name that is reused for another service continues the history of the old one.
