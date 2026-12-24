# Spec Delta

## MODIFIED Requirements

### Requirement: Only the pull request's dependency is looked up

Every ecosystem SHALL discover its dependencies, as for an update. Versions SHALL only be looked up for the dependencies
that have an update on the pull request's branch, whatever their versions. For a group's branch, they SHALL be looked up
for every dependency a rule would put either of whose updates in that group, so both of the group's grouped updates are
reconciled.

#### Scenario: One lookup

- **GIVEN** a repo with dependencies `serde` & `tokio`, & a rebase of the pull request on `serde`'s `next` branch
- **WHEN** it runs
- **THEN** only `serde`'s versions are looked up

#### Scenario: Dependency removed

- **GIVEN** a rebase of a pull request whose branch no discovered dependency has
- **WHEN** it runs
- **THEN** no versions are looked up, the pull request is closed, saying the dependency is no longer used, & its branch
  is deleted

#### Scenario: Grouped pull request

- **GIVEN** a rule putting `golang.org/x/*` in group `golang-x`, dependencies `golang.org/x/net`, `golang.org/x/text` &
  `github.com/spf13/cobra`, & a rebase of `golang-x`'s `next` grouped pull request
- **WHEN** it runs
- **THEN** only `golang.org/x/net` & `golang.org/x/text` have their versions looked up, & the grouped pull request is
  decided from both

### Requirement: A pull request doup can't decide on fails the rebase

When doup can't tell whether the pull request is still wanted, because its dependency's versions couldn't be looked up
or the plugin of its branch couldn't be loaded & was skipped, or, for a grouped pull request, its group is held back as
a plugin its rules could match was skipped, the pull request SHALL be left alone & the repo SHALL NOT be successful.

#### Scenario: Lookup failed

- **GIVEN** a rebase of a pull request on `serde`'s branch, & a lookup of `serde` that fails
- **WHEN** it runs
- **THEN** the report has a dependency error for `serde`, the pull request & its branch are untouched, & the repo isn't
  successful

#### Scenario: Plugin skipped

- **GIVEN** a rebase of a pull request on a branch of the plugin doup adds to every repo, which couldn't be loaded
- **WHEN** it runs
- **THEN** the repo fails saying doup can't tell whether the pull request is still wanted, & the pull request & its
  branch are untouched

#### Scenario: Group held back by a skipped plugin

- **GIVEN** a rebase of a grouped pull request whose rule has no `ecosystems`, & the plugin doup adds to every repo
  couldn't be loaded
- **WHEN** it runs
- **THEN** the repo fails saying doup can't tell whether the pull request is still wanted, & the pull request & its
  branch are untouched

#### Scenario: Group held back by a failed lookup

- **GIVEN** a rebase of `golang-x`'s `next` grouped pull request, & a lookup of `golang.org/x/net`, which a rule puts in
  `golang-x`, that fails
- **WHEN** it runs
- **THEN** the report has a dependency error for `golang.org/x/net`, the grouped pull request & its branch are
  untouched, & the repo isn't successful

## ADDED Requirements

### Requirement: Rebasing a pull request whose update moved into a group closes it

When a rebased pull request's update is now in a group that isn't held back, the pull request SHALL be closed, saying
the group proposes it, & its branch deleted, as an update would. To tell, every dependency a rule would put in that
group SHALL be looked up too. As a rebase never creates a pull request, the group's pull request SHALL be left for the
next update to create.

#### Scenario: Moved into a group

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, & a new rule putting `serde`'s `next` update in
  group `rust`, which has no pull request yet
- **WHEN** the pull request is rebased
- **THEN** it is closed, saying its update is now proposed by group `rust`'s pull request, its branch is deleted, & no
  pull request is created

#### Scenario: Moved into a held back group

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, a new rule putting `serde`'s `next` update &
  `tokio`'s in group `rust`, & a lookup of `tokio` that fails
- **WHEN** the pull request is rebased
- **THEN** `tokio`'s versions are looked up, the report has a dependency error for it, & the pull request & its branch
  are untouched
