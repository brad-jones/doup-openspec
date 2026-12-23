# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
`latest` ones, & within each, in dependency order: by plugin, then name, then registry.

#### Scenario: Next first

- **GIVEN** room for 2 new pull requests, & new updates `cargo serde latest`, `cargo anyhow next` & `cargo tokio next`
- **WHEN** the repo is reconciled
- **THEN** `anyhow` & `tokio`'s `next` updates are created, & `serde`'s `latest` update is deferred

#### Scenario: Same choice every time

- **GIVEN** room for 1 new pull request & the same 3 new updates
- **WHEN** they are reconciled twice
- **THEN** both choose the same update to create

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
