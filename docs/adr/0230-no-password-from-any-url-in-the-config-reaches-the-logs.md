# ADR-0230: No password from any URL in the config reaches the logs

- Status: Accepted, amended by [ADR-0235](0235-text-that-looks-like-a-password-is-hidden-in-a-url.md) (text that looks like a password is hidden as well), and by [ADR-0236](0236-a-port-that-isnt-a-number-is-hidden.md) (so is a port that isn't a number)
- Date: 2026-12-29
- Component: gateway, checker
- Amends: [ADR-0216](0216-the-gate-and-the-checker-write-no-passwords-to-their-logs.md)
- Related: [ADR-0188](0188-config-errors-give-the-line-and-the-reason-not-the-text-around-them.md), [ADR-0215](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md)

## Decision

The gate and the checker hide the password of every URL in their config when they write it to their logs. That includes the gate's `issuer_url` and `checker_url`.

## Rationale

Those two reach the log as well, and the Tailer page shows log lines without a login.

## Notes

The key library logs every failed refresh of the keys with the issuer's URL as it is in the config. A `checker_url` that isn't valid is printed in the startup error.
