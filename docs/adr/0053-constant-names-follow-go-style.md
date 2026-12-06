# ADR-0053: Constant names follow Go style

- Status: Accepted
- Date: 2026-11-02
- Component: process
- Related: [ADR-0054](0054-linear-tracks-the-issues-with-milestones-per-guide-phase.md), [ADR-0055](0055-the-jira-board-is-a-one-off-copy.md)

## Decision

Env var names are exported CamelCase (`LimiterRedisAddr`), storage names, retry cap and bar width are unexported, and parameters no longer share names with imported packages (`redisClient`, `gateConfig`, `limiterCfg`).

## Rationale

Only `main` needs the env names, and a parameter that shares an import's name hides the package inside the function. Aliasing the imports instead was tried and dropped.
