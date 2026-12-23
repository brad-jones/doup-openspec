# ci/rebased-checks Specification

## Purpose

Defines how a pull request's checks & tests run against its commits rebased onto a chosen base commit, in a fast or a
full tier, so pull request runs & the merge queue test exactly the code that would merge, with one set of gates.

## Requirements

### Requirement: Checks run on the pull request rebased onto a base

The checks SHALL test a pull request as its head commit rebased onto a given base commit, & SHALL NOT push the rebased
commits anywhere. The pull request's branch SHALL be left exactly as it was.

#### Scenario: Base has moved on

- **GIVEN** a pull request branched from base commit `B1`, & the base branch now at `B2`
- **WHEN** its checks run with base `B2`
- **THEN** the code checked & tested is the pull request's commits on top of `B2`, & the pull request's branch still
  points at its own head

#### Scenario: Pull request push

- **WHEN** a pull request is pushed
- **THEN** its checks run with the base branch's latest commit, as it is when the run starts, as the base

### Requirement: A rebase that conflicts fails the checks

When the head can't be rebased onto the base without conflicts, the checks SHALL fail with a reason naming the conflict,
& SHALL run no tests.

#### Scenario: Conflicting base

- **GIVEN** a pull request & a base commit that edit the same lines differently
- **WHEN** its checks run with that base
- **THEN** they fail saying the pull request conflicts with the base, & no lint or test runs

### Requirement: Fast & full tiers

The checks SHALL run in one of two tiers. The fast tier SHALL lint & run the unit & integration tests. The full tier
SHALL run everything the fast tier does, plus the end to end tests on every supported platform.

#### Scenario: Fast tier

- **WHEN** the checks run in the fast tier
- **THEN** lint, unit & integration tests run, & no end to end test runs

#### Scenario: Full tier

- **WHEN** the checks run in the full tier
- **THEN** lint, unit & integration tests run, & the end to end tests run on every platform the pull request checks
  cover

#### Scenario: Pull request push

- **WHEN** a pull request is pushed
- **THEN** its checks run in the fast tier, & no end to end test runs for that push

#### Scenario: Merge queue

- **WHEN** the merge queue tests a pull request
- **THEN** its checks run in the full tier, so no pull request that changes code merges without its end to end tests
  passing on the `master` it merges into

### Requirement: Commit messages are linted for the pull request's own commits

The lint SHALL check the commit messages of the pull request's own commits, as rebased, & no others.

#### Scenario: Base with older commits

- **GIVEN** a base whose history has commits from before the commit message rules
- **WHEN** a pull request's checks run with that base
- **THEN** only the pull request's own commits are checked for their messages

### Requirement: Pull request code runs with read-only access

The jobs that run a pull request's code SHALL have read-only access to the repository, & SHALL keep no credential that
could push to it.

#### Scenario: Code under test tries to push

- **GIVEN** a pull request whose tests try to push to the repository
- **WHEN** its checks run
- **THEN** the push is refused

### Requirement: Full checks on demand

A maintainer SHALL be able to run the full tier for any open pull request from this repository, against the base branch
as it is at that moment, without touching the pull request. The run SHALL report its result in its own run, not on the
pull request.

#### Scenario: Trying the slow tests before queueing

- **GIVEN** an open pull request from this repository
- **WHEN** a maintainer starts the on-demand run for it
- **THEN** the full tier runs on its commits rebased onto the current base branch, & the pull request's checks are
  unchanged

### Requirement: Pull requests from forks are refused

The on-demand run SHALL refuse a pull request whose head is in another repository, before running any of its code.

#### Scenario: Fork pull request

- **GIVEN** an open pull request from a fork
- **WHEN** a maintainer starts the on-demand run for it
- **THEN** the run fails saying pull requests from forks aren't accepted, & none of the fork's code runs

### Requirement: A docs-only pull request is only linted, in either tier

When every file the pull request changes between the base & its head is documentation, by the same rule as pull request
runs use, the checks SHALL lint its commit messages & formatting only, & run no unit, integration or end to end tests,
whichever tier was asked for.

#### Scenario: Docs-only pull request in the full tier

- **GIVEN** a pull request that only changes OpenSpec plans
- **WHEN** its checks run in the full tier
- **THEN** its commit messages & formatting are linted, & no test runs

#### Scenario: Code pull request

- **GIVEN** a pull request that changes a Go file
- **WHEN** its checks run in the full tier
- **THEN** lint, unit, integration & end to end tests all run
