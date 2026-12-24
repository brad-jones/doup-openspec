# Spec Delta

## ADDED Requirements

### Requirement: An ecosystem a dependency rule names can't be removed

When an ecosystem to remove is named in any dependency rule's `match.ecosystems`, removing SHALL fail naming the
ecosystem & every rule that names it, by its index, & write nothing, so the config never names an ecosystem it no longer
has.

#### Scenario: Named by a rule

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`, & rule 0 with `match: { ecosystems: [bun] }`
- **WHEN** `bun` is removed
- **THEN** it fails naming `bun` & rule 0, & nothing is written

#### Scenario: Not named by any rule

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`, & a rule with `match: { ecosystems: [go] }`
- **WHEN** `bun` is removed
- **THEN** `bun` is removed & the rule is kept as it was
