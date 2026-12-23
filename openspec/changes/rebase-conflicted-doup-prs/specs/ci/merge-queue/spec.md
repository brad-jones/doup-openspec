# Spec Delta

## MODIFIED Requirements

### Requirement: Pushing to a queued pull request unqueues it

A push to a pull request with auto-merge enabled SHALL turn its auto-merge off, so it leaves the queue until an allowed
login enables it again, unless it is doup's own push: a push by the `brad-jones[bot]` App to a pull request from a
`doup/` branch of this repository that the App opened SHALL leave its auto-merge on. Any test of the pull request still
running SHALL stop, whoever pushed.

#### Scenario: Author pushes a fix

- **GIVEN** a queued pull request
- **WHEN** its author pushes a new commit
- **THEN** its auto-merge is off, its queue status says auto-merge must be enabled again, & it can't merge without an
  allowed login enabling auto-merge again

#### Scenario: doup rebuilds its pull request

- **GIVEN** a queued pull request from `doup/go/latest/<name>-<hash>`, opened by `brad-jones[bot]`, that the queue is
  testing
- **WHEN** doup, as `brad-jones[bot]`, pushes a rebuild of it
- **THEN** its auto-merge stays on & it stays queued, the test of its old head stops, & its new head is tested once it
  is ready again

#### Scenario: Someone else pushes to a doup pull request

- **GIVEN** a queued pull request from a `doup/` branch, opened by `brad-jones[bot]`
- **WHEN** `brad-jones` pushes a commit to it
- **THEN** its auto-merge is off, & it leaves the queue

#### Scenario: The App pushes to a pull request it didn't open from a doup branch

- **GIVEN** a queued pull request from a `doup/` branch that `brad-jones` opened
- **WHEN** `brad-jones[bot]` pushes to it
- **THEN** its auto-merge is off, & it leaves the queue

## ADDED Requirements

### Requirement: A queued doup pull request that conflicts is rebuilt

When a queued pull request from a `doup/` branch of this repository, opened by the `brad-jones[bot]` App, conflicts with
`master`, the queue SHALL have doup bring that pull request up to date on the latest `master`, as `doup update` would,
without anyone acting & without changing any other pull request. Every other conflicting pull request SHALL be left to
its author.

#### Scenario: The pull request ahead of it merges

- **GIVEN** #41 & #42 queued, where #42 is from a `doup/` branch & was opened by `brad-jones[bot]`
- **WHEN** #41 merges & #42 now conflicts with `master`
- **THEN** doup rebuilds #42 on the new `master`, #42 stays queued, & it is tested once it is ready again

#### Scenario: Several conflict at once

- **GIVEN** queued doup pull requests #42 & #43, which both conflict with `master`
- **WHEN** the queue looks for work
- **THEN** doup rebuilds both, & no other pull request is changed

#### Scenario: Not a doup pull request

- **GIVEN** a queued pull request from the branch `fix-login` that conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** nothing rebuilds it, & its queue status says it conflicts with `master` & must be rebased

#### Scenario: A doup branch someone else opened

- **GIVEN** a queued pull request from a `doup/` branch that `brad-jones` opened, which conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** nothing rebuilds it

#### Scenario: Not queued

- **GIVEN** a doup pull request without auto-merge, which conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** the queue doesn't rebuild it, & it waits for the next scheduled dependency update

### Requirement: A rebuild never runs alongside a dependency update

A rebuild SHALL NOT run at the same time as a dependency update, & SHALL NOT be started while a dependency update or
another rebuild is running or waiting to run, so neither replaces the other. The queue SHALL start it once none is.

#### Scenario: A dependency update is running

- **GIVEN** a queued doup pull request that conflicts with `master`, while the scheduled dependency update is running
- **WHEN** the queue looks for work
- **THEN** it doesn't start a rebuild yet, & the first time it looks after the update has ended, it starts one if the
  pull request still conflicts

#### Scenario: A rebuild is running

- **GIVEN** a rebuild of #42 is running
- **WHEN** doup pull request #43 starts to conflict with `master`
- **THEN** #43's rebuild starts once #42's has ended

### Requirement: A rebuild is asked for once per head & master

The queue SHALL ask for at most one rebuild of a pull request for each pair of its head & `master`. When that rebuild
has ended & the pull request still conflicts with the same `master`, the queue SHALL NOT ask again until the pull
request or `master` moves.

#### Scenario: The rebuild fails

- **GIVEN** a rebuild of #42 that failed, & left #42 & `master` as they were
- **WHEN** the queue looks for work again
- **THEN** it doesn't rebuild #42 again, & #42's queue status says it conflicts with `master` & must be rebased

#### Scenario: Master moves after a failed rebuild

- **GIVEN** a rebuild of #42 that failed on `M1`
- **WHEN** `master` moves to `M2` & #42 still conflicts
- **THEN** the queue rebuilds #42 again, on `M2`

### Requirement: A pull request being rebuilt says so

While a rebuild of a queued, conflicting pull request is due or running, its queue status SHALL say that it conflicts
with `master` & that doup is rebuilding it, rather than asking for a rebase.

#### Scenario: Rebuild started

- **GIVEN** a queued doup pull request that conflicts with `master`
- **WHEN** the queue starts its rebuild
- **THEN** its queue status says `conflicts with master, doup is rebuilding it`

#### Scenario: Rebuild waiting for a dependency update

- **GIVEN** a queued doup pull request that conflicts with `master`, while a dependency update is running
- **WHEN** the queue looks for work
- **THEN** its queue status says `conflicts with master, doup is rebuilding it`
