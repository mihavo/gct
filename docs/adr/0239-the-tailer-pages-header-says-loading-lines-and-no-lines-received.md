# ADR-0239: The Tailer page's header says "Loading lines" and "No lines received"

- Status: Accepted
- Date: 2026-12-29
- Component: dashboard
- Related: [ADR-0173](0173-the-dashboard-says-when-no-result-has-ever-arrived.md), [ADR-0218](0218-the-tailer-sends-a-sign-of-life-every-two-seconds.md), [ADR-0219](0219-the-tailer-page-disconnects-while-it-isnt-shown-and-catches-up-later.md)

## Decision

Until the tailer's first answer, the header of the Tailer page says "Loading lines", also each time the user comes back to the page. When the tailer can't be reached and the page has no lines, the header says "No lines received".

## Alternatives rejected

- Keeping "Live" after coming back, until the answer arrives. It flickers less, but for a moment the page says something it doesn't know.
- "No lines yet" for a tailer that can't be reached, as in the mockups. A working tailer without lines shows the same words.
