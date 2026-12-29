# ADR-0188: Config errors give the line and the reason, not the text around them

- Status: Accepted, amended by [ADR-0233](0233-a-config-error-never-shows-a-urls-password.md) (the reason doesn't name the faulty word when it holds a URL's password)
- Date: 2026-12-29
- Component: infra
- Related: [ADR-0002](0002-generic-loader-loadyaml-t-any-path-t-error.md), [ADR-0003](0003-yaml-via-github-com-goccy-go-yaml.md), [ADR-0187](0187-the-checker-refuses-a-target-without-a-name.md)

## Decision

When a config file can't be parsed, the error gives the file, the line and column if the YAML library knows them, and the reason. It doesn't quote the lines around the mistake.

## Rationale

The YAML library quotes those lines by default, and startup errors go to the log. With a wrong value next to a target's URL, the log got the URL with its password.

## Alternatives rejected

- Keeping the quoted lines, which make the mistake easier to see.

## Notes

The reason can still name the faulty word itself, such as a duration without a unit or an alias that doesn't exist.
