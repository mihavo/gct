# ADR-0175: The targets answer extends the shape of the health answer

- Status: Accepted
- Date: 2026-12-28
- Component: checker, dashboard
- Related: [ADR-0139](0139-the-health-answer-names-each-targets-state.md), [ADR-0152](0152-the-targets-answer-has-result-names-and-no-error-texts.md), [ADR-0153](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md), [ADR-0162](0162-the-targets-answer-counts-failed-probes-in-a-row.md), [ADR-0163](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md)

## Decision

`GET /targets` has the same `targets` list as `GET /health`, with one entry per configured target in config order and the same `name` and `health`. Each entry also has `result`, `status`, `duration_ms`, `failed_in_a_row` and `probed_at`. Next to the list are `now`, `stale` and `failure_threshold`.

```json
{
  "now": "2026-12-28T14:02:09Z",
  "stale": false,
  "failure_threshold": 2,
  "targets": [
    { "name": "inventory", "health": "healthy", "result": "FAIL", "status": 503, "duration_ms": 5, "failed_in_a_row": 1, "probed_at": "2026-12-28T14:02:08Z" },
    { "name": "search", "health": "unknown", "result": "PENDING", "failed_in_a_row": 0 }
  ]
}
```

## Notes

`status` is left out when the target didn't answer. `status`, `duration_ms` and `probed_at` are left out for a target that hasn't been probed yet. Times are RFC 3339 in UTC, and `duration_ms` is in whole milliseconds, rounded up so that no probe shows as 0. The order is the config's, so the dashboard sorts the list itself.
