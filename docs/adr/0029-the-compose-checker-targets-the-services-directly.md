# ADR-0029: The compose checker targets the services directly

- Status: Accepted
- Date: 2026-10-22
- Component: checker, infra
- Related: [ADR-0007](0007-no-dummy-backends-in-go-code.md), [ADR-0023](0023-one-dockerfile-for-all-three-programs.md), [ADR-0026](0026-local-time-in-the-container-via-embedded-tzdata.md), [ADR-0034](0034-the-compose-demo-timeout-is-10-s.md)
- Amends: [ADR-0028](0028-the-compose-demo-is-a-small-stress-test.md)

## Decision

Each target is `http://<service>:80/` instead of `http://gate:8080/<service>`.

## Rationale

Through the gate, a stopped upstream still answers, because the gate itself replies 502. The connection never fails, so `OutcomeUnreachable` could never appear. Direct targets make Docker's DNS stop resolving a stopped container, which gives a `*net.OpError` with `Op == "dial"`. Stopping `billing` on 2026-10-22 turned its row magenta with a real DNS error.

## Notes

`configs/checker.yml` still goes through `localhost:8080`, because container names do not resolve from the host. The checker's `depends_on: gate` no longer matches what it checks.
