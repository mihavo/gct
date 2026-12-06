# ADR-0054: Linear tracks the issues, with milestones per guide phase and labels per component

- Status: Accepted
- Date: 2026-11-14
- Component: process
- Related: [ADR-0053](0053-constant-names-follow-go-style.md), [ADR-0055](0055-the-jira-board-is-a-one-off-copy.md)

## Decision

Project GCT in team Engineering, one milestone per guide phase, one Done issue per built feature, review items and open questions as Backlog issues, and `gateway`, `checker`, `tailer`, `infra` and `Question` as workspace labels. `tracker.md` maps keys and holds the rules.

## Rationale

Michael replaced the Nextfin team with Engineering for one-person learning management, and Claude recommended Linear for solo use. His own reason for Linear over Jira was not stated.

## Alternatives rejected

One Linear project per component and parent issues as epics, because label views give the per-component view with no restructuring. The saved views themselves are not created yet, since the connector cannot make them.
