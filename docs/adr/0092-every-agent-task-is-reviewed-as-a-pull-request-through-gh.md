# ADR-0092: Every agent task is reviewed as a pull request through gh

- Status: Accepted, amended by [ADR-0279](0279-a-pull-request-merges-once-every-check-has-passed.md) (a pull request merges once every check has passed)
- Date: 2026-12-17
- Component: process
- Related: [ADR-0091](0091-agents-implement-the-tasks-and-every-change-is-reviewed.md)

## Decision

Each agent task is reviewed as a GitHub pull request from a branch named with its Linear issue key, and small related tasks can share one. All GitHub work goes through the `gh` command line. A pull request is squash-merged once it is accepted.

## Rationale

Review comments stay with the code, and checks can run on every change. `gh` is already installed and signed in, and it works from every agent's worktree.

## Alternatives rejected

Reviewing each diff in the Claude Code diff pane before merging.

A GitHub MCP server in place of `gh`.

## Notes

The pull requests are opened from the reviewing account, and GitHub does not let an author approve their own pull request, so acceptance is given in a comment or in chat. The repository is public, so review comments are public. No GitHub Actions workflow runs the checks yet.
