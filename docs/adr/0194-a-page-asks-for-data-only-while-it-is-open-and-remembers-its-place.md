# ADR-0194: A page asks for data only while it is open, and remembers its place

- Status: Accepted, amended by [ADR-0219](0219-the-tailer-page-disconnects-while-it-isnt-shown-and-catches-up-later.md) (the Tailer page doesn't mark its lines as old), and by [ADR-0234](0234-a-name-in-the-address-doesnt-change-the-health-or-handling-filter.md) (on the Checker and the Gate page, a name in the address doesn't change the remembered filter)
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0171](0171-the-selected-target-stays-selected-until-the-user-picks-another.md), [ADR-0172](0172-the-dashboard-asks-at-once-when-its-tab-is-shown-again.md), [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md)
- Related: [ADR-0189](0189-each-dashboard-page-has-its-own-address.md)

## Decision

Only the page that is open asks its program for data. When the user comes back to a page from another one, its selection and its filters are as they were. Its last data is shown as old until an answer arrives, as after a hidden tab.

## Alternatives rejected

- Starting fresh each time, with nothing remembered and nothing old to show.
- Asking all three programs all the time. Switching pages is instant, and the navigation could warn about a page that isn't open, but the programs do three times the work for one visible page.

## Notes

A name in the address wins over what the page remembers. A reload forgets everything, because it is kept only in memory.
