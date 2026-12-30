# ADR-0190: A link to a dashboard page carries what to show in the address

- Status: Accepted, amended by [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md) (a page that is opened again without a name in its address uses the selection from before), and by [ADR-0237](0237-an-empty-target-in-the-address-counts-as-no-name.md) (an empty target counts as no name), and by [ADR-0238](0238-an-empty-route-in-the-address-counts-as-no-name.md) (so does an empty route), and by [ADR-0288](0288-the-address-says-when-the-history-view-is-open.md) (the address also says when the History view is open)
- Date: 2026-12-29
- Component: dashboard
- Amends: [ADR-0171](0171-the-selected-target-stays-selected-until-the-user-picks-another.md)
- Related: [ADR-0183](0183-the-show-in-tailer-button-says-soon.md), [ADR-0189](0189-each-dashboard-page-has-its-own-address.md)

## Decision

A link from one dashboard page to another puts the name to show in the address, such as `/tailer?text=orders`, `/checker?target=orders` or `/gate?route=orders`. The page reads it when it opens. Selecting a row or typing a filter afterwards doesn't change the address.

## Rationale

The back button goes to the previous page, not through every row that was selected.

## Alternatives rejected

- An address that always follows the selection and the filter. A reload would keep them, but the address has to be kept in step with the page.
- Keeping the name only in memory. A reload loses it, and the link can't be opened in a new tab.

## Notes

After a click on another row, a reload selects the one from the address again. Without a name in the address, a page opens as [ADR-0171](0171-the-selected-target-stays-selected-until-the-user-picks-another.md) says.
