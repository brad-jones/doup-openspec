# Spec Delta

## MODIFIED Requirements

### Requirement: Existing doup work is observed

Before reconciling, the repo's `doup/` branches SHALL be inspected (each branch's tip, the authors of its own commits &
whether it is behind the default branch), its open pull requests from `doup/` branches listed, & the pull requests
closed without merging on the branches of every available update listed, a group's branches included.

#### Scenario: Observed

- **GIVEN** a repo with a `doup/` branch, an open doup pull request & a closed one
- **WHEN** the repo is updated
- **THEN** reconciliation sees the branch with its tip, authors & whether it is behind, & both pull requests

#### Scenario: Closed grouped pull request

- **GIVEN** a group `types` with a `next` grouped update, & a pull request on its branch closed without merging
- **WHEN** the repo is updated
- **THEN** reconciliation sees the closed pull request

### Requirement: Updates are built in their own worktree

Each update SHALL be applied in a fresh worktree of its branch, started from the default branch, by a fresh writable
container of its ecosystem plugin, & a grouped update by a fresh writable container of each ecosystem plugin with an
update in it (see the core/grouping capability). Whatever changed SHALL be committed as doup & pushed. An update that
changes nothing SHALL fail its action, & nothing SHALL be pushed.

#### Scenario: Update applied

- **WHEN** an update of `serde` to `1.4.0` is executed
- **THEN** the plugin applies it in a worktree of the update's branch, & the change is committed as doup & pushed to
  that branch

#### Scenario: Nothing changed

- **GIVEN** an ecosystem plugin whose update changes no file
- **WHEN** the update is executed
- **THEN** its action fails saying nothing changed, & no branch is pushed & no pull request opened

#### Scenario: Grouped update applied

- **WHEN** a grouped update holding `golang.org/x/net` & `golang.org/x/text` is executed
- **THEN** both are applied in one worktree of the group's branch, & the change is committed once as doup & pushed to
  that branch

### Requirement: A failed version lookup only affects its dependency

The versions of every discovered dependency SHALL be looked up. A lookup that fails SHALL be recorded as a dependency
error, & the repo SHALL carry on with every other dependency. The branches & pull requests of that dependency, & of
every group a rule would put either of its updates in, SHALL be left alone.

#### Scenario: One lookup fails

- **GIVEN** dependencies `serde` & `tokio`, & a lookup of `serde` that fails
- **WHEN** the repo is updated
- **THEN** the report has a dependency error for `serde`, `tokio`'s updates are still made, & `serde`'s pull requests &
  branches are untouched

#### Scenario: A grouped dependency's lookup fails

- **GIVEN** a rule putting `golang.org/x/*` in group `golang-x`, dependencies `golang.org/x/net`, `golang.org/x/text` &
  `tokio`, & a lookup of `golang.org/x/net` that fails
- **WHEN** the repo is updated
- **THEN** the report has a dependency error for `golang.org/x/net`, `golang-x`'s grouped pull requests & branches are
  untouched, & `tokio`'s updates are still made
