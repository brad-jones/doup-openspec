# Spec Delta

## ADDED Requirements

### Requirement: Waiting never holds up the work it waits for

No job of a pull request run, & nothing that decides whether a pull request can merge, SHALL take up a slot of the
repository's limited capacity to run jobs only to wait for the repository's own jobs or checks to finish, so that
however many runs start at once, the jobs they wait for can always start. A wait for an outside reviewer SHALL have a
short limit & give up on a reviewer that never comes.

#### Scenario: Burst of pull requests

- **GIVEN** more pull requests are pushed at once than the repository can run jobs for at the same time
- **WHEN** their runs start
- **THEN** every job that holds a slot is doing work, the others wait in line for one, & every run finishes as slots
  free up, without any job timing out because the jobs it waited for couldn't start

#### Scenario: The merge queue during a burst

- **GIVEN** many pull requests whose runs are still going
- **WHEN** the merge queue has a pull request to test
- **THEN** its jobs wait in line with everyone else's, & none of the jobs ahead of them is only waiting for the
  repository's own jobs or checks

#### Scenario: Waiting for an outside reviewer

- **GIVEN** a pull request run waiting for an AI reviewer that isn't one of the repository's own jobs
- **WHEN** the reviewer hasn't returned within the run's limit
- **THEN** the run gives up on that reviewer & carries on, so the slot it held is freed within that limit

## MODIFIED Requirements

### Requirement: A conflicted pull request stops its run

When the base moves while a pull request's run is still going, whether its jobs are running or waiting to start, & the
pull request now conflicts with the base, the rest of the run SHALL be cancelled, & the pull request SHALL show a reason
that names the conflict & says to rebase onto the base branch. The run SHALL NOT be stopped on an unsettled answer. A
conflicted pull request SHALL NOT be approved by that run.

#### Scenario: Base moves during the run

- **GIVEN** a pull request whose run has started
- **WHEN** another pull request merges into the base & this one now conflicts with it
- **THEN** its checks, tests, reviews & approval still to come are cancelled or never start, & the pull request shows
  that it conflicts with its base & must be rebased

#### Scenario: Base moves during the reviews

- **GIVEN** a pull request whose checks & tests passed & whose reviews have started
- **WHEN** it starts conflicting with its base
- **THEN** the reviews still running are stopped when the merge queue next looks at the pull requests, & the pull
  request is not approved by that run

#### Scenario: Base moves while the queue is testing

- **GIVEN** the merge queue is testing another pull request, & this pull request's reviews have started
- **WHEN** the base moves (eg: the release pull request merges) & this pull request now conflicts with it
- **THEN** the reviews already asked for may finish, the rest of the run is stopped once the queue's test has ended, &
  the pull request is not approved by that run

#### Scenario: Release pull request

- **GIVEN** the release pull request, whose run skips its checks, tests & reviews
- **WHEN** the base moves while its run is going
- **THEN** its run is never stopped for a conflict

#### Scenario: Base moves & the pull request still merges

- **GIVEN** a pull request whose run has started
- **WHEN** another pull request merges into the base & this one still merges cleanly
- **THEN** its run carries on

#### Scenario: Answer not yet settled

- **GIVEN** the base has moved & GitHub reports a pull request's mergeability as unknown
- **WHEN** it is asked whether the pull request's run should stop
- **THEN** the run is neither stopped nor kept on that answer, & it is asked again later

#### Scenario: Conflict resolved

- **GIVEN** a pull request whose run was stopped by a conflict
- **WHEN** its author rebases it onto the base & pushes
- **THEN** the new run checks, tests, reviews & approves it as normal

## REMOVED Requirements

### Requirement: A conflict watch guards the whole run

**Reason**: A watch that lasts the whole run holds a slot of the repository's job capacity while it only waits, which
starved every other job when many pull requests ran at once. A conflict can only appear in a running pull request when
the base moves, so it is now looked for when the base moves, by something that holds no slot while it waits.

**Migration**: Covered by "A conflicted pull request stops its run" (stopping when the base moves, never on an unsettled
answer) & "Waiting never holds up the work it waits for".
