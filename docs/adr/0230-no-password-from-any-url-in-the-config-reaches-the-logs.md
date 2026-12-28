# ADR-0230: No password from any URL in the config reaches the logs

- Status: Accepted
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
