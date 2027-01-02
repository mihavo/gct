# ADR-0208: The gate answers its status at GET /routes

- Status: Accepted, amended by [ADR-0309](0309-the-gates-status-lists-the-instances-of-every-route.md) (health and breaker are given for each instance)
- Date: 2026-12-29
- Component: gateway, dashboard
- Related: [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md), [ADR-0175](0175-the-targets-answer-extends-the-shape-of-the-health-answer.md), [ADR-0195](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md), [ADR-0198](0198-the-gate-page-tells-a-gate-without-a-checker-from-one-that-lost-it.md), [ADR-0199](0199-the-gate-page-says-when-the-checker-has-no-target-for-a-route.md), [ADR-0200](0200-the-gate-page-shows-the-rate-limits-rule-but-no-callers.md), [ADR-0202](0202-the-gate-page-shows-the-settings-a-route-really-uses.md), [ADR-0207](0207-the-gate-works-out-each-routes-request-handling.md)

## Decision

The status port answers `GET /routes` with one entry per configured route, in config order, and with the breaker and the settings as objects of their own.

```json
{
  "now": "2026-12-29T14:02:19Z",
  "checker": "fresh",
  "rate_limit": { "bucket_size": 10, "refill_tokens": 1, "refill_per_ms": 1000 },
  "routes": [
    {
      "name": "payments",
      "prefix": "/payments",
      "handling": "turned_away",
      "reason": "breaker_open",
      "health": "healthy",
      "breaker": { "state": "open", "opened_at": "2026-12-29T14:02:07Z" },
      "settings": {
        "upstream_timeout_ms": 10000,
        "retries": 2,
        "retry_delay_ms": 100,
        "breaker_failure_threshold": 5,
        "breaker_open_ms": 30000
      }
    }
  ]
}
```

## Alternatives rejected

- All values of a route on one level, as in `GET /targets`.
- The settings at an address of their own, because they never change while the gate runs. The two answers would have to fit together, also after the gate restarts.

## Notes

- `checker` is `fresh`, `lost` or `not_used`.
- `handling` is `forwarded`, `turned_away`, `testing` or `ready_to_test`. `reason` is `unhealthy` or `breaker_open`, and is there only for `turned_away`.
- `health` is `healthy`, `unhealthy`, `unknown` or `no_target`. It is `unknown` for every route unless `checker` is `fresh`.
- `breaker.state` is `closed`, `open` or `half-open`. `failed_in_a_row` is there only while it is closed, because the gate resets the count when the breaker opens. `opened_at` is there only while it is open.
- Times are RFC 3339 in UTC, and durations are whole milliseconds, rounded up.
- Requests to the status port aren't written to the gate's log. The dashboard asks every two seconds, and those lines would fill the Tailer page.
