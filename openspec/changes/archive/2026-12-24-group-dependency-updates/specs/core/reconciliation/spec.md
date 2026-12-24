# Spec Delta

## MODIFIED Requirements

### Requirement: Up to two updates per dependency

A dependency with new versions SHALL get a `next` update to its next version, unless that is its current version, & a
`latest` update to its latest version, unless that is its current or next version. Each update SHALL have a branch of
its own, named for its plugin, kind & dependency, unless a dependency rule puts it in a group: then it is proposed by
its group's grouped update of its kind, on the group's branch (see the core/grouping capability).

#### Scenario: Next & latest

- **GIVEN** `serde` at `1.2.3`, with next `1.4.0` & latest `2.0.0`, found by `cargo`
- **WHEN** it is reconciled
- **THEN** there is a `next` update to `1.4.0` on `doup/cargo/next/serde-<hash>` & a `latest` update to `2.0.0` on
  `doup/cargo/latest/serde-<hash>`

#### Scenario: No latest

- **GIVEN** `serde` at `1.2.3`, with next `1.4.0` & no latest
- **WHEN** it is reconciled
- **THEN** there is only a `next` update

#### Scenario: Up to date

- **GIVEN** a dependency whose lookup found no new versions
- **WHEN** it is reconciled
- **THEN** it has no updates

#### Scenario: Next update grouped

- **GIVEN** `serde` with next `1.4.0` & latest `2.0.0`, & a rule putting `next` updates of `serde` in group `rust`
- **WHEN** it is reconciled
- **THEN** its `next` update is in `rust`'s `next` grouped update on `doup/group/next/rust-<hash>`, & its `latest`
  update is on `doup/cargo/latest/serde-<hash>`

### Requirement: Updates go in a fixed order

When the limits leave room for only some of the updates that would be created, `next` updates SHALL be chosen before
`latest` ones, & within each, grouped updates SHALL come first, by group name, then every other update in dependency
order: by plugin, then name, then registry.

#### Scenario: Next first

- **GIVEN** room for 2 new pull requests, & new updates `cargo serde latest`, `cargo anyhow next` & `cargo tokio next`
- **WHEN** the repo is reconciled
- **THEN** `anyhow` & `tokio`'s `next` updates are created, & `serde`'s `latest` update is deferred

#### Scenario: Same choice every time

- **GIVEN** room for 1 new pull request & the same 3 new updates
- **WHEN** they are reconciled twice
- **THEN** both choose the same update to create

#### Scenario: Groups first

- **GIVEN** room for 1 new pull request, a new `next` update of `cargo anyhow` & a new `next` grouped update of group
  `types`
- **WHEN** the repo is reconciled
- **THEN** the `types` grouped update is created & `anyhow`'s update is deferred

### Requirement: Unclaimed pull requests are closed

Every open pull request from a `doup/` branch that no update claims SHALL be closed, eg: one whose dependency was
removed or is up to date, whose plugin is no longer configured, whose update is now in a group, or that is a group's
whose updates are all gone or whose group no rule makes any more. A pull request whose update is now in a group that is
held back SHALL be kept open until the group can be built.

#### Scenario: Dependency removed

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, & no `serde` dependency any more
- **WHEN** it is reconciled
- **THEN** the pull request is closed, saying the dependency is no longer used

#### Scenario: Already up to date

- **GIVEN** an open pull request for `serde`, which is now at its newest version
- **WHEN** it is reconciled
- **THEN** the pull request is closed, saying the dependency is already up to date

#### Scenario: Moved into a group

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, & a new rule putting `serde`'s `next` update in
  group `rust`
- **WHEN** it is reconciled
- **THEN** the pull request is closed, saying its update is now proposed by group `rust`'s pull request

#### Scenario: Group with nothing to update

- **GIVEN** an open pull request on group `types`'s `next` branch, & no `@types/*` dependency with a `next` update any
  more
- **WHEN** it is reconciled
- **THEN** the pull request is closed, saying the group has no updates of its kind any more

#### Scenario: Group no longer made

- **GIVEN** an open pull request on group `types`'s `next` branch, & no rule naming the group `types` any more
- **WHEN** it is reconciled
- **THEN** the pull request is closed, saying no dependency rule makes this group any more

#### Scenario: Moved into a held back group

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, a new rule putting `serde`'s `next` update in group
  `rust`, & `rust`'s `next` grouped update held back as another member's lookup failed
- **WHEN** it is reconciled
- **THEN** the pull request isn't closed & its branch is kept

### Requirement: A failed lookup protects its dependency

The branches of a dependency whose versions couldn't be looked up SHALL be protected: no pull request on them SHALL be
closed & none of them SHALL be deleted, as it can't be told whether they are still wanted. So SHALL the branches of
every group a rule would put either of its updates in.

#### Scenario: Lookup failed

- **GIVEN** an open pull request for `serde`, whose lookup failed
- **WHEN** the repo is reconciled
- **THEN** the pull request isn't closed & its branch isn't deleted

#### Scenario: Lookup of a group's dependency failed

- **GIVEN** a rule putting `golang.org/x/*` in group `golang-x`, an open `next` grouped pull request of `golang-x`, & a
  failed lookup of `golang.org/x/net`
- **WHEN** the repo is reconciled
- **THEN** the grouped pull request isn't closed, rebuilt or deleted, & its branch is kept

## ADDED Requirements

### Requirement: Grouped updates are reconciled like a dependency's

A grouped update SHALL be decided as a dependency's update is, from its branch, its version & its fingerprint: skipped
when its branch is foreign or a pull request on it was closed without merging at its version, created when it has no
open pull request, & otherwise rebuilt or skipped as up to date. A grouped update SHALL count as one pull request
against the limits.

#### Scenario: New group

- **GIVEN** a `next` grouped update of 3 updates with no branch & no pull request, & room for 1 new pull request
- **WHEN** it is reconciled
- **THEN** it is created, as one pull request

#### Scenario: Declined group

- **GIVEN** a grouped pull request closed without merging at the grouped update's version
- **WHEN** it is reconciled
- **THEN** it is skipped, saying that pull request proposed these updates & was closed without being merged

#### Scenario: Declined, then a version changes

- **GIVEN** a grouped pull request closed without merging, & one of its updates now at a newer version
- **WHEN** it is reconciled
- **THEN** the grouped update is created again

#### Scenario: A decline doesn't carry into a group

- **GIVEN** pull request #7 on `doup/cargo/next/serde-<hash>` closed without merging at `1.4.0`, & a new rule putting
  `serde`'s `next` update to `1.4.0` in group `rust`
- **WHEN** the repo is reconciled
- **THEN** `rust`'s `next` grouped update holding it is created, as #7 declined `serde`'s own update, not the group's

#### Scenario: Someone pushed

- **GIVEN** an open grouped pull request whose branch has a commit by `dev@acme.com`
- **WHEN** it is reconciled
- **THEN** it is skipped, saying someone else has pushed to it, & its branch is kept

### Requirement: A grouped pull request is rebuilt when its updates change

An open grouped pull request whose version isn't its grouped update's, because an update joined or left the group or an
update's version changed, SHALL be rebuilt, saying the updates it groups changed.

#### Scenario: Update joined

- **GIVEN** an open `next` grouped pull request of group `types` holding `@types/node`
- **WHEN** `@types/react` gets a `next` update on a later run
- **THEN** the pull request is rebuilt to hold both, saying the updates it groups changed

### Requirement: A group is held back while a plugin it could match is skipped

When an ecosystem plugin is skipped as it couldn't be loaded, the branches of every group a rule could put its updates
in SHALL be protected, as for a failed lookup: a rule could put them there when it names that group & its `ecosystems`
is left out or lists the plugin. Such a grouped update SHALL be skipped rather than created or rebuilt.

#### Scenario: doup's ecosystem skipped

- **GIVEN** a rule without `ecosystems` putting every `next` update in group `all`, an open `next` grouped pull request
  of `all`, & the `doup` ecosystem skipped
- **WHEN** the repo is reconciled
- **THEN** the grouped pull request isn't rebuilt or closed, & its branch is kept

#### Scenario: Plugin the rule can't match

- **GIVEN** a rule with `ecosystems: [go]` putting updates in group `golang-x`, & the `doup` ecosystem skipped
- **WHEN** the repo is reconciled
- **THEN** `golang-x`'s grouped updates are reconciled as usual

### Requirement: A held back group says why

A grouped update held back by a failed lookup or a skipped plugin SHALL be skipped with a reason naming the dependency
whose versions couldn't be looked up, or the plugin that was skipped, & saying the group is left as it is until it can
be built in full.

#### Scenario: Reason

- **GIVEN** a `next` grouped update of `golang-x` held back as `golang.org/x/net`'s lookup failed
- **WHEN** its reason is rendered
- **THEN** it names `golang.org/x/net` & says the group is left as it is until its versions can be looked up

#### Scenario: Skipped plugin's reason

- **GIVEN** a `next` grouped update of `all` held back as the `doup` ecosystem was skipped
- **WHEN** its reason is rendered
- **THEN** it names `doup`, says the group is left as it is until the plugin can be loaded, & says to run `doup lock` if
  its image isn't locked
