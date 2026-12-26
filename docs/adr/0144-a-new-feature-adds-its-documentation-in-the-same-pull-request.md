# ADR-0144: A new feature adds its documentation in the same pull request

- Status: Accepted
- Date: 2026-12-26
- Component: process
- Amends: [ADR-0141](0141-a-change-updates-its-docs-page-in-the-same-pull-request.md)
- Related: [ADR-0099](0099-an-adversarial-test-agent-follows-each-implementation-task.md), [ADR-0120](0120-a-demo-script-is-tested-by-running-it-against-the-stack.md)

## Decision

A pull request that implements a new feature also adds its documentation to the site in `docs/`: a new page, or a new section when an existing page already covers the topic. A pull request that implements a changed spec, such as an amended decision record or a changed setting, updates every page that describes the old behavior.

## Notes

A new page also needs an entry in `docs/docs.json`, or it doesn't show in the navigation.

A decision record is committed before the code it describes, so the site doesn't change with the record. It changes with the pull request that implements it, because the site describes only what works on `main`.

A pull request with nothing to document, such as a refactoring, says so in its description.
