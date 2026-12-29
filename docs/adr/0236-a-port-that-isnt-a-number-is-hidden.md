# ADR-0236: A port that isn't a number is hidden

- Status: Accepted
- Date: 2026-12-29
- Component: gateway, checker
- Amends: [ADR-0230](0230-no-password-from-any-url-in-the-config-reaches-the-logs.md)
- Related: [ADR-0188](0188-config-errors-give-the-line-and-the-reason-not-the-text-around-them.md), [ADR-0215](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md), [ADR-0235](0235-text-that-looks-like-a-password-is-hidden-in-a-url.md)

## Decision

When the port of a URL in the config isn't a number, the gate and the checker hide it in their logs. `http://user:s3` is printed as `http://user:***`. The message still says which route, target or setting it is and that the port is invalid.

## Alternatives rejected

- Printing it as it is. A typo in a port stays visible, but so does the start of a password that YAML has cut off.

## Notes

A URL without quotes ends at a comma inside `{...}` and at a ` #`, so `{url: http://user:s3,cret@host}` loads as `http://user:s3`. If the part before the cut has only digits, it looks like a normal port and is printed.
