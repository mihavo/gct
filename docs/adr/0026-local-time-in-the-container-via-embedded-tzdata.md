# ADR-0026: Local time in the container via embedded tzdata

- Status: Accepted
- Date: 2026-10-22
- Component: checker, infra
- Related: [ADR-0007](0007-no-dummy-backends-in-go-code.md), [ADR-0023](0023-one-dockerfile-for-all-three-programs.md), [ADR-0024](0024-the-round-table-prints-to-stdout-not-through-slog.md), [ADR-0025](0025-the-round-table-redraws-in-place-on-a-terminal-only.md), [ADR-0027](0027-colour-is-applied-to-whole-lines-after-the-tabwriter-flush.md), [ADR-0028](0028-the-compose-demo-is-a-small-stress-test.md), [ADR-0029](0029-the-compose-checker-targets-the-services-directly.md), [ADR-0033](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md), [ADR-0034](0034-the-compose-demo-timeout-is-10-s.md)

## Decision

`cmd/checker/main.go` blank-imports `time/tzdata`, and the compose service sets `TZ: ${TZ:-Europe/Athens}`. The host's own `TZ` wins when it is set.

## Rationale

`gcr.io/distroless/static-debian12` ships no timezone database, so `time.Now()` returned UTC and `TZ` alone had nothing to read. The import embeds the IANA database in the binary, which grew from 10,736,146 to 11,149,138 bytes.

## Alternatives rejected

Mounting the host's `/etc/localtime`, which on macOS is a symlink into `/var/db/timezone` and does not resolve inside the container.
