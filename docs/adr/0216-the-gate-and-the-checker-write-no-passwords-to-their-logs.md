# ADR-0216: The gate and the checker write no passwords to their logs

- Status: Accepted, amended by [ADR-0230](0230-no-password-from-any-url-in-the-config-reaches-the-logs.md) (the rule covers every URL in the config, not only those of upstreams and targets)
- Date: 2026-12-29
- Component: gateway, checker
- Related: [ADR-0188](0188-config-errors-give-the-line-and-the-reason-not-the-text-around-them.md), [ADR-0215](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md)

## Decision

When the gate or the checker writes an upstream's or a target's URL to its log, a password in that URL is hidden. This is done before the Tailer page is released.

## Rationale

The Tailer page shows log lines in a browser, without a login.

## Alternatives rejected

- Leaving the lines as they are, because whoever reaches the tailer's port can often read the log files too.

## Notes

Two kinds of lines print a password today: the gate's lines about a failed upstream request, and the checker's row for a target whose URL is invalid. Go already hides it in the errors of failed requests. The gate's startup errors about a route's `location` print the URL too.
