# ADR-0261: The checker refuses target names that aren't valid UTF-8

- Status: Accepted
- Date: 2026-12-30
- Component: checker
- Related: [ADR-0258](0258-the-checker-refuses-control-characters-in-target-names.md)

## Decision

The checker doesn't start when a target's name isn't valid UTF-8. The error names the target.

## Rationale

Such a name can shift the columns of the table, and the Tailer page then can't show that round as one row. Two different names of this kind can look the same in the answers of the checker's endpoints.

## Alternatives rejected

- Replacing the invalid bytes in the table only. Two such names could still look the same in the answers.
- Accepting them, because only an unusual config has such a name.

## Notes

Invalid bytes typed into the YAML file are already replaced when the file is loaded. A value with `!!binary` can still contain them.
