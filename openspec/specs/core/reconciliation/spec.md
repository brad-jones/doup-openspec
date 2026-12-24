# core/reconciliation Specification

## Purpose

Defines how doup decides what to do in a repo from what it observed: which updates to propose, which pull requests to
create, update, skip or close, & which branches to delete, each with a reason written for the repo's maintainers.

## Requirements

### Requirement: Reconciling only decides

Reconciling SHALL decide a repo's actions from what was observed alone, without any I/O. The same observations SHALL
always give the same actions, in the same order.

#### Scenario: Deterministic

- **WHEN** the same observations are reconciled twice
- **THEN** both give equal actions, in the same order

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

### Requirement: Someone else's work is never overwritten

A branch SHALL be foreign when anyone other than doup authored a commit on it that isn't on the default branch, or when
it can't be compared with the default branch. An update whose branch is foreign SHALL be skipped, whether or not it has
a pull request. A foreign branch SHALL never be deleted.

#### Scenario: Maintainer pushed a fix

- **GIVEN** an open doup pull request whose branch has a commit by `dev@acme.com`
- **WHEN** it is reconciled
- **THEN** its update is skipped, saying someone else has pushed to it, & its branch is kept

#### Scenario: Unrelated histories

- **GIVEN** an update's branch whose history can't be compared with the default branch
- **WHEN** it is reconciled
- **THEN** its update is skipped & its branch is kept

### Requirement: A new update gets a pull request

An update SHALL be created, its branch pushed & a pull request opened, when its branch has no open pull request, it has
no pull request closed without merging at its version, its branch isn't foreign, & the repo's pull request limits leave
room for it.

#### Scenario: First time

- **GIVEN** an update with no branch & no pull request, & no limit reached
- **WHEN** it is reconciled
- **THEN** it is created

#### Scenario: Closed at an older version

- **GIVEN** an update to `1.4.0` whose branch only has a pull request closed at `1.3.0`
- **WHEN** it is reconciled
- **THEN** it is created

### Requirement: New pull requests are kept within the limits

The updates that would be created SHALL be created only while there is room: no more than `max_open` minus the open pull
requests from `doup/` branches that remain open, & no more than `max_new_per_hour` minus the pull requests from `doup/`
branches created in the current UTC hour. A limit of `0` leaves no bound. Updates of open pull requests, closes &
deletes SHALL never be limited.

#### Scenario: Open limit

- **GIVEN** `max_open: 10`, 8 open doup pull requests that stay open, & 5 new updates
- **WHEN** the repo is reconciled
- **THEN** 2 updates are created & 3 are deferred

#### Scenario: Hourly limit

- **GIVEN** `max_new_per_hour: 2`, a doup pull request created earlier this UTC hour & since merged, & 3 new updates
- **WHEN** the repo is reconciled
- **THEN** 1 update is created & 2 are deferred

#### Scenario: Both limits

- **GIVEN** `max_open: 10` with 9 doup pull requests open, `max_new_per_hour: 5` with none created this hour, & 3 new
  updates
- **WHEN** the repo is reconciled
- **THEN** 1 update is created, as the tighter limit allows, & 2 are deferred

#### Scenario: Limits off

- **GIVEN** `max_open: 0` & `max_new_per_hour: 0`, & 40 new updates
- **WHEN** the repo is reconciled
- **THEN** all 40 are created

#### Scenario: Already over the limit

- **GIVEN** `max_open: 5`, 7 open doup pull requests that stay open, one of them at an older version than its update, &
  2 new updates
- **WHEN** the repo is reconciled
- **THEN** both new updates are deferred, & the pull request at the older version is still updated

#### Scenario: Closing frees room

- **GIVEN** `max_open: 10`, 10 open doup pull requests of which 2 are closed by this reconciliation, & 3 new updates
- **WHEN** the repo is reconciled
- **THEN** 2 updates are created & 1 is deferred

#### Scenario: Every open doup pull request counts

- **GIVEN** `max_open: 2`, an open doup pull request whose branch someone else has pushed to, one of a dependency whose
  lookup failed, & a new update
- **WHEN** the repo is reconciled
- **THEN** the new update is deferred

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

### Requirement: A deferred update waits for a later run

An update held back by a limit SHALL be skipped as deferred, its reason naming the setting of the limit it reached, that
limit's value, what the limit counts once the run's new pull requests are added, & that raising the setting lets more
through. When both limits are full, the reason SHALL name `max_open`. Its branch SHALL be kept, & it SHALL be decided
afresh, & created if there is room, by a later run.

#### Scenario: Deferred reason

- **GIVEN** `max_open: 10` & 10 open doup pull requests that stay open
- **WHEN** a new update is reconciled
- **THEN** it is skipped, its reason saying 10 doup pull requests are open & `pull_requests.max_open` allows 10, so it
  waits for a later run

#### Scenario: Deferred after partial creates

- **GIVEN** `max_open: 10`, 8 open doup pull requests that stay open, & 5 new updates
- **WHEN** the repo is reconciled
- **THEN** 2 are created, & each of the 3 deferred says 10 doup pull requests are open & `pull_requests.max_open` allows
  10

#### Scenario: Over the limit reason

- **GIVEN** `max_open: 5` & 7 open doup pull requests that stay open
- **WHEN** a new update is reconciled
- **THEN** its reason says 7 doup pull requests are open & `pull_requests.max_open` allows 5

#### Scenario: Hourly reason

- **GIVEN** `max_open: 0`, `max_new_per_hour: 2` & 2 doup pull requests created this UTC hour
- **WHEN** a new update is reconciled
- **THEN** it is skipped, its reason saying 2 doup pull requests were opened this hour &
  `pull_requests.max_new_per_hour` allows 2, so it waits for a later run

#### Scenario: Both full

- **GIVEN** `max_open: 10` with 10 open doup pull requests that stay open, & `max_new_per_hour: 2` with 2 created this
  hour
- **WHEN** a new update is reconciled
- **THEN** its reason names `pull_requests.max_open`

#### Scenario: Branch kept

- **GIVEN** a deferred update whose branch exists, isn't foreign & has no pull request
- **WHEN** the repo is reconciled
- **THEN** the branch isn't deleted

#### Scenario: Room on a later run

- **GIVEN** an update deferred by `max_open`, & one of the open doup pull requests merged since
- **WHEN** the repo is reconciled again
- **THEN** the update is created

#### Scenario: Paired update deferred

- **GIVEN** `serde` with a `next` update that is created & a `latest` update that is deferred
- **WHEN** the `next` pull request's body is built
- **THEN** it doesn't link to a `latest` pull request

### Requirement: A closed version is never proposed again

An update SHALL be skipped when any pull request on its branch was closed without merging at the update's version. That
is how a maintainer declines a version.

#### Scenario: Declined version

- **GIVEN** an update to `1.4.0` & pull request #7 on its branch closed without merging at `1.4.0`
- **WHEN** it is reconciled
- **THEN** it is skipped, saying #7 proposed this version & was closed without being merged

### Requirement: An open pull request is kept current

An update whose branch has an open pull request, & isn't foreign, SHALL rebuild it when the pull request is at another
version, when its fingerprint doesn't match the current one, or when its branch is behind the default branch. Otherwise
it SHALL be skipped as up to date.

#### Scenario: New version

- **GIVEN** an open pull request at `1.3.0` & an update to `1.4.0` on its branch
- **WHEN** it is reconciled
- **THEN** the pull request is updated, saying a newer version is available

#### Scenario: doup changed

- **GIVEN** an open pull request at `1.4.0` whose fingerprint has another ecosystem image than the current one
- **WHEN** it is reconciled
- **THEN** the pull request is updated, saying the ecosystem plugin changed

#### Scenario: Behind

- **GIVEN** an open pull request at `1.4.0`, with a matching fingerprint, whose branch is behind the default branch
- **WHEN** it is reconciled
- **THEN** the pull request is updated, saying it is rebuilt on the latest default branch

#### Scenario: Up to date

- **GIVEN** an open pull request at `1.4.0`, with a matching fingerprint, whose branch isn't behind
- **WHEN** it is reconciled
- **THEN** it is skipped as up to date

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

### Requirement: Unused doup branches are deleted

Every `doup/` branch that isn't foreign, that no update uses & no pull request remaining open uses SHALL be deleted, eg:
the branch of a pull request being closed, of a closed or merged pull request, or an orphan.

#### Scenario: Merged

- **GIVEN** a `doup/` branch whose pull request was merged, & no update for it
- **WHEN** it is reconciled
- **THEN** the branch is deleted

#### Scenario: Branch of a closed pull request

- **GIVEN** an open pull request being closed
- **WHEN** it is reconciled
- **THEN** its branch is deleted after it is closed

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

### Requirement: Every action has a reason

Every action SHALL carry a typed reason saying why it was decided: why an update was created, updated or skipped, why a
pull request was closed & why a branch was deleted. Each reason SHALL render as sentences written for the repo's
maintainers.

#### Scenario: Rendered reason

- **GIVEN** an update skipped as pull request #7 was closed at its version
- **WHEN** its reason is rendered
- **THEN** it reads as a sentence saying #7 proposed this version & was closed without being merged, so doup won't
  propose it again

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
