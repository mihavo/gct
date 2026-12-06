# ADR-0055: The Jira board is a one-off copy

- Status: Accepted
- Date: 2026-11-14
- Component: process
- Related: [ADR-0053](0053-constant-names-follow-go-style.md), [ADR-0054](0054-linear-tracks-the-issues-with-milestones-per-guide-phase.md)

## Decision

Jira project `GCT` (team-managed Kanban) with epics per component and phases as labels, made once and not kept in sync with Linear.

## Rationale

Michael asked for the same structure on a new board. The Jira connector cannot create projects, and the project he created came out team-managed, which has no fix versions or components.

## Alternatives rejected

Adding the issues to the existing sample projects.
