# ADR-0308: The History view asks again when the targets arrive again

- Status: Accepted
- Date: 2027-01-02
- Component: dashboard
- Related: [ADR-0172](0172-the-dashboard-asks-at-once-when-its-tab-is-shown-again.md), [ADR-0287](0287-the-history-view-reads-the-history-on-a-change-of-health-and-every-minute.md)
- Amends: [ADR-0287](0287-the-history-view-reads-the-history-on-a-change-of-health-and-every-minute.md)

## Decision

An open History view also asks for the history when the targets' health arrives again after it couldn't be read.

## Rationale

After a short loss of the connection, the bars would otherwise stay marked as old for up to a minute while the health next to them is current.

## Alternatives rejected

- Waiting for the next change of health or the next minute, as before.
- Asking every 10 seconds after any failure. It also helps when only the history can't be read, but it is one more interval to explain.
