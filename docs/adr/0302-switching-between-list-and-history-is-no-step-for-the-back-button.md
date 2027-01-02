# ADR-0302: Switching between List and History is no step for the back button

- Status: Accepted
- Date: 2027-01-02
- Component: dashboard
- Related: [ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md), [ADR-0194](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md), [ADR-0288](0288-the-address-says-when-the-history-view-is-open.md)

## Decision

Switching between List and History replaces the address of the current step in the browser's history and adds no new step. An address without `view=history` always opens List, also when History was open before.

## Rationale

The back button goes to the previous page, as with selecting and filtering ([ADR-0190](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md)). The address alone says which view is open.

## Alternatives rejected

- A new step for every switch. The back button would go through every switch before it leaves the page.
- The Checker page remembers its view, like its selection and filters. The address `/checker` would then sometimes open History.

## Notes

Coming back to `/checker?view=history` with the back button opens History. The link to the Checker page in the navigation opens List. The selection, the filter and the search are remembered in both cases.
