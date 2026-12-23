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
- **THEN** its auto-merge stays on & it stays queued, the test of its old head stops, & its new head is tested once its
  checks pass & it is approved again, with nobody acting

#### Scenario: Someone else pushes to a doup pull request

- **GIVEN** a queued pull request from a `doup/` branch, opened by `brad-jones[bot]`
- **WHEN** `brad-jones` pushes a commit to it
- **THEN** its auto-merge is off, & it leaves the queue

#### Scenario: The App pushes to a doup branch someone else opened

- **GIVEN** a queued pull request from a `doup/` branch that `brad-jones` opened
- **WHEN** `brad-jones[bot]` pushes to it
- **THEN** its auto-merge is off, & it leaves the queue

#### Scenario: The App pushes to another pull request it opened

- **GIVEN** a queued pull request that `brad-jones[bot]` opened from a branch outside `doup/`
- **WHEN** `brad-jones[bot]` pushes to it
- **THEN** its auto-merge is off, & it leaves the queue

### Requirement: Every open pull request shows where it stands

Every open pull request into `master` SHALL have a queue status that says where it stands: being tested, its place in
the queue & who is ahead of it, what it is waiting for, passed, or failed & why. A pull request that conflicts with
`master` SHALL say so, whether or not it is queued, & while doup is due to rebuild it or is rebuilding it, SHALL say
that instead of asking for a rebase.

#### Scenario: Not queued

- **GIVEN** an open pull request without auto-merge, that isn't a draft & doesn't conflict with `master`
- **WHEN** the queue updates its statuses
- **THEN** its queue status is waiting, saying auto-merge isn't enabled

#### Scenario: Conflicted & queued

- **GIVEN** a queued pull request that conflicts with `master`, & that doup isn't rebuilding
- **WHEN** the queue updates its statuses
- **THEN** its queue status says it conflicts with `master` & must be rebased

#### Scenario: Conflicted & not queued

- **GIVEN** an open pull request without auto-merge that conflicts with `master`, eg: one whose run was stopped when
  `master` moved
- **WHEN** the queue updates its statuses
- **THEN** its queue status says it conflicts with `master` & must be rebased, not that auto-merge isn't enabled

#### Scenario: Rebuild started

- **GIVEN** a queued doup pull request that conflicts with `master`
- **WHEN** the queue starts its rebuild
- **THEN** its queue status says `conflicts with master, doup is rebuilding it`

#### Scenario: Rebuild waiting for a dependency update

- **GIVEN** a queued doup pull request that conflicts with `master`, while a dependency update is running
- **WHEN** the queue updates its statuses
- **THEN** its queue status says `conflicts with master, doup is rebuilding it`

### Requirement: A queued pull request that needs attention has no label

A queued pull request SHALL NOT carry the `will-merge` label while it needs someone to act before it can merge: while it
is a draft, isn't approved, has unresolved review threads, conflicts with `master`, has no checks run on its head, or
its checks finished without passing. A conflicting pull request that doup is rebuilding SHALL NOT carry it either, as it
can't merge as it is.

#### Scenario: Waiting for approval

- **GIVEN** a pull request that isn't approved yet
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `will-merge` label, its queue status says it is waiting for approval, & it carries the
  label once it is approved

#### Scenario: Draft

- **GIVEN** a queued draft pull request
- **WHEN** the queue updates its labels
- **THEN** it doesn't carry the `will-merge` label, & it carries the label once it is marked ready for review

#### Scenario: Unresolved review thread

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** a reviewer leaves a review thread on it
- **THEN** it loses the label, & carries it again once every thread is resolved

#### Scenario: Conflicts with master

- **GIVEN** a queued pull request carrying the `will-merge` label, that isn't a doup pull request
- **WHEN** `master` moves & the pull request now conflicts with it
- **THEN** it loses the label, & its queue status says it conflicts with `master` & must be rebased

#### Scenario: doup pull request conflicts with master

- **GIVEN** a queued doup pull request carrying the `will-merge` label
- **WHEN** `master` moves & the pull request now conflicts with it
- **THEN** it loses the label while doup rebuilds it, & its queue status says doup is rebuilding it

#### Scenario: No checks run on its head

- **GIVEN** a queued, approved pull request with no checks run on its head, eg: one retargeted onto `master`
- **WHEN** the queue updates its labels
- **THEN** it doesn't carry the `will-merge` label, & its queue status says it is waiting for checks

#### Scenario: Checks failed

- **GIVEN** a queued pull request
- **WHEN** its checks finish without passing
- **THEN** it doesn't carry the `will-merge` label

### Requirement: A pull request regains the label once it qualifies

A queued pull request that lost the `will-merge` label, or never had it, SHALL carry it as soon as it qualifies while
still queued, eg: once it is approved, marked ready, its threads are resolved or its checks are re-run & pass. A push to
fix it turns its auto-merge off, so it is labelled again only once it is queued again, unless it is doup's own push to
its own pull request, after which it is labelled again as soon as it qualifies.

#### Scenario: Approved after queueing

- **GIVEN** a queued pull request without the label, waiting for approval
- **WHEN** it is approved
- **THEN** it carries the `will-merge` label

#### Scenario: Checks re-run & pass

- **GIVEN** a queued, approved pull request without the label, as its checks failed
- **WHEN** its checks are re-run & pass, without a push
- **THEN** it carries the `will-merge` label

#### Scenario: Fixed by a push

- **GIVEN** a queued pull request without the label, as it conflicts with `master`
- **WHEN** its author rebases it & pushes
- **THEN** its auto-merge is off & it doesn't carry the label, until an allowed login enables auto-merge again

#### Scenario: Rebuilt by doup

- **GIVEN** a queued doup pull request without the label, as it conflicts with `master`
- **WHEN** doup rebuilds it, & its new head's checks pass & it is approved
- **THEN** it carries the `will-merge` label, with nobody queueing it again

## ADDED Requirements

### Requirement: A queued doup pull request that conflicts is rebuilt

A doup pull request is one from a `doup/` branch of this repository, opened by the `brad-jones[bot]` App. When a queued
doup pull request conflicts with `master`, the queue SHALL have doup bring that pull request up to date on the latest
`master`, as `doup update` would, without anyone acting & without changing any other pull request. Every other
conflicting pull request SHALL be left to its author.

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

#### Scenario: A doup branch from a fork

- **GIVEN** a pull request from a fork's `doup/` branch with auto-merge enabled, which conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** nothing rebuilds it, & its queue status says pull requests from forks aren't accepted

#### Scenario: Not queued

- **GIVEN** a doup pull request without auto-merge, which conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** the queue doesn't rebuild it, & it waits for the next scheduled dependency update

#### Scenario: Failed in the queue

- **GIVEN** a queued doup pull request whose queue test fails because its rebase onto `master` conflicts
- **WHEN** the queue reports the failure
- **THEN** its auto-merge is off & it leaves the queue, & the queue doesn't rebuild it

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

- **GIVEN** a rebuild of #42 that failed, & left #42 & `master` as they were, & no dependency update or rebuild is
  running
- **WHEN** the queue looks for work again
- **THEN** it doesn't rebuild #42 again, & #42's queue status says it conflicts with `master` & must be rebased

#### Scenario: Master moves after a failed rebuild

- **GIVEN** a rebuild of #42 that failed on `M1`
- **WHEN** `master` moves to `M2` & #42 still conflicts
- **THEN** the queue rebuilds #42 again, on `M2`
