# ADR-0211: The tailer keeps its latest 2,000 lines and sends them first

- Status: Accepted, amended by [ADR-0226](0226-nothing-moves-on-the-tailer-page-while-someone-has-scrolled-up.md) (while someone has scrolled up, the page keeps up to 2,000 waiting lines as well)
- Date: 2026-12-29
- Component: tailer, dashboard
- Related: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md), [ADR-0210](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md)

## Decision

The tailer keeps the newest 2,000 lines of all sources together in memory. A page that connects gets them first and then the new ones. The page also keeps the newest 2,000.

## Rationale

A line that explains a problem is often written before someone opens the page. The gate logs `route is unhealthy` only once, so "Show in Tailer" would otherwise open an empty page.

## Alternatives rejected

- Starting empty, as in the mockups. The page would have to be open before the problem starts.
- Reading back the last part of each log file. It also works after a restart of the tailer, but nothing in the files says how the lines of different programs were ordered.

## Notes

With the demo's six targets and little traffic, 2,000 lines are about 7 minutes. In a burst of 200 lines a second they are 10 seconds. After a restart, the memory is empty.
