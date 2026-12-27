# ADR-0155: The dashboard is built with Vite, React and Hono

- Status: Accepted
- Date: 2026-12-27
- Component: dashboard
- Related: [ADR-0154](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md)

## Decision

The page is a React app in TypeScript, built with Vite. The Node server uses Hono.

## Alternatives rejected

- Next.js, which has the page and the server in one framework.
- SvelteKit, which isn't React.

## Notes

The build, the development setup and the server have to be wired together by hand. Packages are installed with pnpm, and tests run with Vitest.
