# ADR-0215: The tailer serves log lines without a login on an unpublished port

- Status: Accepted
- Date: 2026-12-29
- Component: tailer, dashboard, infra
- Related: [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md), [ADR-0152](0152-the-targets-answer-has-result-names-and-no-error-texts.md), [ADR-0157](0157-the-dashboard-is-published-on-localhost-without-a-login.md), [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md), [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md)

## Decision

An optional `server` block in the tailer's config opens a port that serves the lines. It has no auth, and compose doesn't publish it. Without the block, the tailer only prints, as today. Lines are served as they are, with the IP addresses, paths, URLs and error texts in them.

## Rationale

Without those values the page is of little use.

## Alternatives rejected

- Replacing addresses in the lines before serving them. The tailer would have to recognize them in any text and would miss some, and the page would differ from the log.
- Waiting until the dashboard has a login.

## Notes

[ADR-0152](0152-the-targets-answer-has-result-names-and-no-error-texts.md) keeps target URLs and error texts out of `GET /targets`, and still does. The checker's table has both, so whoever reaches the tailer's port or the dashboard can read them. Safety depends on the network, and a deployment that publishes either port shows its logs.
