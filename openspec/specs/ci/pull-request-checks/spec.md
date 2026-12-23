# ci/pull-request-checks Specification

## Purpose

Defines what every pull request run checks before it can be merged, & the order in which its deterministic checks & its
paid AI reviews run, without any job holding a slot only to wait for the repository's own jobs.

## Requirements

### Requirement: A docs-only pull request runs no tests

When every file a pull request changes is documentation, its run SHALL lint its commit messages & the formatting of its
files, & SHALL run no unit, integration or end to end tests. Documentation is Markdown anywhere in the repository
(including agent skills & instructions), an OpenSpec change's `.openspec.yaml`, the license, & the agent harness's
generated lock file.

#### Scenario: Plans & decision records only

- **GIVEN** a pull request that only adds OpenSpec plans & ADRs
- **WHEN** its run starts
- **THEN** its commit messages & formatting are linted, & no unit, integration or end to end test runs

#### Scenario: Agent skill change

- **GIVEN** a pull request that changes an agent skill's Markdown & the harness's generated lock file
- **WHEN** its run starts
- **THEN** it is checked as docs-only

#### Scenario: Docs & code

- **GIVEN** a pull request that changes a README & a Go file
- **WHEN** its run starts
- **THEN** it is linted & tested in full, as a code change

#### Scenario: Badly formatted docs

- **GIVEN** a docs-only pull request whose Markdown isn't formatted
- **WHEN** its run lints it
- **THEN** the run fails on the formatting

### Requirement: Documentation that tests read counts as code

Markdown that a test reads SHALL count as code, so a pull request that changes it is tested in full. That is the OpenRPC
specification's `SPEC.md` & `README.md`, whose embedded documents are validated by the unit tests, & any file under a
`testdata/` directory.

#### Scenario: OpenRPC spec edited

- **GIVEN** a pull request that only changes `projects/doup_openrpc/SPEC.md`
- **WHEN** its run starts
- **THEN** it is linted & tested in full

#### Scenario: Test fixture edited

- **GIVEN** a pull request that only changes a Markdown file under a `testdata/` directory
- **WHEN** its run starts
- **THEN** it is linted & tested in full

### Requirement: A docs-only pull request is still reviewed

A docs-only pull request SHALL be reviewed by the AI reviewers & approved as any other pull request is, once its lint
has passed.

#### Scenario: Reviewed after the lint

- **GIVEN** a docs-only pull request whose lint passes
- **WHEN** its run continues
- **THEN** the AI reviewers are asked to review it, & it is approved if they are all happy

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

### Requirement: Reviews start only on a settled mergeable answer

A pull request run SHALL request no AI review until its checks & tests have passed & GitHub has given a settled answer,
at that moment, that the pull request is mergeable. When GitHub can't settle the answer within a time limit, the run
SHALL fail as undetermined, saying so, & request no review. The run SHALL NOT approve a pull request that conflicts with
its base when it would approve it.

#### Scenario: Conflict found before the reviews

- **GIVEN** a pull request run whose checks & tests pass
- **WHEN** GitHub reports the pull request as conflicting when the reviews would start
- **THEN** no reviewer is asked to review & no review summary is posted by that run

#### Scenario: Never settles

- **GIVEN** a pull request run whose checks & tests pass
- **WHEN** GitHub keeps reporting its mergeability as unknown until the time limit runs out
- **THEN** the run fails as undetermined & no AI review is requested by that run

#### Scenario: Conflicts by the time it would be approved

- **GIVEN** a pull request whose reviewers are all happy
- **WHEN** it conflicts with its base by the time the run would approve it
- **THEN** it isn't approved, & the run says it conflicts with its base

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
