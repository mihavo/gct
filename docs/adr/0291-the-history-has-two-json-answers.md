# ADR-0291: The history has two JSON answers, one for all targets and one for single probes

- Status: Accepted, amended by [ADR-0295](0295-the-history-answer-says-from-when-on-history-is-kept.md) (the answer has `kept_from`), and by [ADR-0301](0301-the-end-of-a-period-of-target-probes-isnt-part-of-it.md) (the end of a period, and which error wins)
- Date: 2026-12-30
- Component: checker, dashboard
- Related: [ADR-0130](0130-the-checker-health-endpoint-has-no-auth.md), [ADR-0151](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md), [ADR-0152](0152-the-targets-answer-has-result-names-and-no-error-texts.md), [ADR-0175](0175-the-targets-answer-extends-the-shape-of-the-health-answer.md), [ADR-0283](0283-single-probes-are-kept-for-24-hours-and-longer-around-a-change-of-health.md), [ADR-0284](0284-the-history-tells-a-checker-that-wasnt-running-from-missing-data.md), [ADR-0285](0285-the-page-works-out-uptime-bars-and-incidents.md), [ADR-0286](0286-the-history-answer-has-daily-totals-and-at-most-1-000-outages-per-target.md)

## Decision

The checker answers two new requests on its existing server, as JSON and without a login.

`GET /history` has the last 90 UTC days of every configured target, today included:

```json
{
  "now": "2026-12-28T14:02:09Z",
  "available": true,
  "running": [{ "from": "2026-12-28T07:52:00Z", "to": "2026-12-28T14:02:08Z" }],
  "targets": [{
    "name": "orders",
    "complete_from": "2026-09-30T00:00:00Z",
    "days": [{ "day": "2026-12-28", "healthy_ms": 21307000, "unhealthy_ms": 900000 }],
    "outages": [{ "from": "2026-12-28T13:47:08Z", "result": "UNREACHABLE" }],
    "no_data": [{ "from": "2026-12-28T07:52:00Z", "to": "2026-12-28T07:52:01Z" }]
  }]
}
```

`GET /history/probes?target=orders&from=...&to=...` has the single target probes of one target, for one hour at most:

```json
{
  "now": "2026-12-28T14:02:09Z",
  "available": true,
  "kept": [{ "from": "2026-12-28T13:40:00Z", "to": "2026-12-28T13:50:00Z" }],
  "probes": [{ "at": "2026-12-28T13:47:08Z", "result": "UNREACHABLE", "duration_ms": 1, "failed_in_a_row": 2 }]
}
```

## Rationale

There is one client with two fixed questions, and it uses every field. Both answers need only the standard library and look like the checker's other ones.

## Alternatives rejected

A GraphQL API. It has a typed schema, and a new view could ask for other fields without a change in the checker. But it saves no request and no data here, it needs a library, and without a login it needs limits on what a query may cost.

## Notes

- `running` lists when the checker was running, and `no_data` the time in which it was running but the target's health wasn't known.
- An outage that is still going on has no `to`.
- `complete_from` is the time from which all outages and all `no_data` of a target are in the answer.
- `status` is left out when the target didn't answer, as in `GET /targets`.
- When the history can't be used, `available` is `false` and only `now` is sent with it. The status code is still `200`.
- A target that isn't in the config gets `404`. A period that is missing, wrong or longer than an hour gets `400`.
- GraphQL is worth another look when other programs read the history with different needs. An answer that combines several programs belongs in the dashboard's server.
