# ADR-0228: Scrolling on the Tailer page is checked by hand

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard, process
- Related: [ADR-0099](0099-an-adversarial-test-agent-follows-each-implementation-task.md), [ADR-0158](0158-the-dashboard-has-its-own-ci-job.md), [ADR-0211](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md), [ADR-0225](0225-long-lines-on-the-tailer-page-scroll-sideways.md), [ADR-0226](0226-nothing-moves-on-the-tailer-page-while-someone-has-scrolled-up.md)

## Decision

The dashboard's automatic tests cover which lines the Tailer page shows, holds back and reports as missing. That nothing moves while someone has scrolled up, that long lines scroll sideways, and that a burst of 200 lines a second stays readable are checked by hand in compose before the page is done. The steps are written into the task.

## Rationale

The tests run without a real browser, and there nothing has a height or a scroll position.

## Alternatives rejected

- A few tests in a real browser for the scrolling, which add a tool to the required CI job and make it slower.
- Both.

## Notes

A later change can break the scrolling without a failing test.
