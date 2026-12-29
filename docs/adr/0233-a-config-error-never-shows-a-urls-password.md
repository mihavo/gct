# ADR-0233: A config error never shows a URL's password

- Status: Accepted
- Date: 2026-12-29
- Component: infra
- Amends: [ADR-0188](0188-config-errors-give-the-line-and-the-reason-not-the-text-around-them.md)
- Related: [ADR-0230](0230-no-password-from-any-url-in-the-config-reaches-the-logs.md)

## Decision

When a config file can't be parsed, the reason in the error doesn't show a URL's password either, also when the URL is part of the faulty word. This holds for all four programs. A faulty word without a password is still named.

## Rationale

A stray `|`, `>` or `*` on a URL's own line makes the YAML library quote the URL in the reason, and startup errors go to the log.

## Alternatives rejected

- Naming the faulty word in every case, as [ADR-0188](0188-config-errors-give-the-line-and-the-reason-not-the-text-around-them.md) allowed.
