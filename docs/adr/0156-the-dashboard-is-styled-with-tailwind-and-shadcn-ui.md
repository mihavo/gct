# ADR-0156: The dashboard is styled with Tailwind CSS and shadcn/ui

- Status: Accepted
- Date: 2026-12-27
- Component: dashboard
- Related: [ADR-0155](0155-the-dashboard-is-built-with-vite-react-and-hono.md)

## Decision

The dashboard uses Tailwind CSS for styling and shadcn/ui for its components.

## Alternatives rejected

- Tailwind CSS without a component library.
- CSS Modules.

## Notes

shadcn/ui copies the source of its components into the repository, so they are reviewed and maintained as part of it.
