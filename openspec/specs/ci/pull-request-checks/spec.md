# ci/pull-request-checks Specification

## Purpose

Defines what every pull request run checks before it can be merged, & the order in which its deterministic checks, its
conflict watch & its paid AI reviews run.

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

### Requirement: A conflict watch guards the whole run

Every pull request run SHALL watch whether the pull request can merge into its base for the whole run, from its start
until every other job of the run has finished. A mergeable answer SHALL NOT end the watch, as the base can move at any
time. The watch SHALL NOT act on an unsettled answer.

#### Scenario: Mergeable throughout

- **GIVEN** a pull request that stays mergeable for its whole run
- **WHEN** the run's other jobs have all finished
- **THEN** the conflict watch passes, & it never held up any other job

#### Scenario: Conflict appears during the tests

- **GIVEN** a pull request reported mergeable when its run started
- **WHEN** another pull request merges into the base while the tests run, & this one now conflicts with it
- **THEN** the conflict watch finds the conflict before the tests finish

#### Scenario: Answer not yet settled

- **GIVEN** GitHub reports a pull request's mergeability as unknown
- **WHEN** the conflict watch asks
- **THEN** it keeps watching, neither passing nor failing on that answer

#### Scenario: Release pull request

- **GIVEN** the release pull request, whose run skips its checks, tests & reviews
- **WHEN** a run starts for it
- **THEN** the conflict watch is skipped too

### Requirement: A conflicted pull request stops its run

When the pull request is found to conflict with its base, at any point in its run, the run SHALL fail with a reason that
names the conflict & says to rebase onto the base branch, & the jobs still to come or still running SHALL be cancelled.
A conflicted pull request SHALL NOT be approved by that run.

#### Scenario: Base moves during the run

- **GIVEN** a pull request whose run has started
- **WHEN** another pull request merges into the base & this one now conflicts with it
- **THEN** the run fails saying the pull request conflicts with its base & must be rebased, & its checks, tests, reviews
  & approval still to come are cancelled or never start

#### Scenario: Base moves during the reviews

- **GIVEN** a pull request whose checks & tests passed & whose reviews have started
- **WHEN** it starts conflicting with its base
- **THEN** the reviews still running are stopped, & the pull request is not approved by that run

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
