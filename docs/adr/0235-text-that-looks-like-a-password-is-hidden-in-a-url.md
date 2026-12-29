# ADR-0235: Text that looks like a password is hidden in a URL

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, checker
- Amends: [ADR-0230](0230-no-password-from-any-url-in-the-config-reaches-the-logs.md)
- Related: [ADR-0215](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md), [ADR-0216](0216-the-gate-and-the-checker-write-no-passwords-to-their-logs.md), [ADR-0233](0233-a-config-error-never-shows-a-urls-password.md)

## Decision

When the gate or the checker writes a URL from its config to its log, everything between the first `:` after the scheme and the last `@` is hidden, also when it may be a port and a path. `http://host:8080/x?mail=a@b` is printed as `http://host:***@b`. The cause of an error is left out as well when it could show a part of that text.

## Alternatives rejected

- Printing such a URL as it is. A password with an unescaped `/` or `?` after some digits looks the same and would reach the log.

## Notes

A URL without a password loses its port and its path in the log if it has a port and an `@` later on. The `@` can be written as `%40` to avoid that.
