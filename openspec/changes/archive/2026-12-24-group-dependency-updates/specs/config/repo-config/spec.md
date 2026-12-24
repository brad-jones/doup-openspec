# Spec Delta

## ADDED Requirements

### Requirement: Dependency rules

A repo config SHALL have an optional `dependency_rules` list. Each rule SHALL have a `group` & an optional `match`, an
object with optional `ecosystems`, `names` & `kinds`, each a non-empty list. `kinds` SHALL only hold `next` & `latest`,
`names` SHALL hold non-empty patterns, & no other key SHALL be accepted. Rules SHALL keep the order they are written in.

#### Scenario: Group rule

- **WHEN** a repo config has `dependency_rules: [{ match: { ecosystems: [go], names: ["golang.org/x/*"] }, group:
  golang-x }]`
- **THEN** the config is valid & its one rule groups `go`'s `golang.org/x/*` updates as `golang-x`

#### Scenario: No rules

- **WHEN** a repo config has no `dependency_rules`
- **THEN** the config is valid & no update is grouped

#### Scenario: Unknown kind

- **WHEN** a rule has `match: { kinds: [major] }`
- **THEN** loading fails with a schema error at `/dependency_rules/0/match/kinds/0`

#### Scenario: Empty criterion

- **WHEN** a rule has `match: { names: [] }`
- **THEN** loading fails with a schema error at `/dependency_rules/0/match/names`

#### Scenario: Rule without a group

- **WHEN** a rule has only `match: { names: ["@types/*"] }`
- **THEN** loading fails with a schema error at `/dependency_rules/0`

#### Scenario: Unknown key

- **WHEN** a rule has `group_name: types`
- **THEN** loading fails with a schema error at `/dependency_rules/0/group_name`

#### Scenario: Set from the env

- **WHEN** `DOUP_REPO_DEPENDENCY_RULES__0__GROUP=all` is set & the repo config has no rules
- **THEN** every repo's merged config has one rule, without `match`, grouping every update as `all`

### Requirement: Group names are safe in branch names

A rule's `group` SHALL match `[a-z][a-z0-9-]*`, so it can name a branch as written.

#### Scenario: Valid group

- **WHEN** a rule has `group: golang-x`
- **THEN** the config is valid

#### Scenario: Invalid group

- **WHEN** a rule has `group: Golang_X`
- **THEN** loading fails with a schema error at `/dependency_rules/0/group`

### Requirement: Rules name ecosystems of the config

Every name in a rule's `match.ecosystems` SHALL be the name of one of the config's ecosystem plugins (see Plugin names),
or `doup`, the ecosystem doup adds itself. Any other name SHALL fail loading with an error naming the rule & the name.

#### Scenario: Unknown ecosystem

- **GIVEN** a repo config whose ecosystems are `go` & `bun`
- **WHEN** a rule has `match: { ecosystems: [npm] }`
- **THEN** loading fails with an error naming rule 0 & `npm`

#### Scenario: Named by id

- **GIVEN** an ecosystem with `id: go-tools` & `use: go`
- **WHEN** a rule has `match: { ecosystems: [go-tools] }`
- **THEN** the config is valid

#### Scenario: doup's own ecosystem

- **WHEN** a rule has `match: { ecosystems: [doup] }` & no ecosystem in the config is named `doup`
- **THEN** the config is valid
