# Spec Delta

## Purpose

Defines what every pull request run checks before it can be merged, & the order in which its deterministic checks, its
conflict watch & its paid AI reviews run.

## ADDED Requirements

### Requirement: A conflict watch runs alongside the checks

Every pull request run SHALL watch whether the pull request can merge into its base, in parallel with its checks & tests
rather than before or after them. The watch SHALL keep asking until GitHub gives a settled answer, & SHALL NOT act on an
unsettled one.

#### Scenario: Mergeable pull request

- **GIVEN** a pull request that merges cleanly into its base
- **WHEN** a run starts for it
- **THEN** the conflict watch passes as soon as GitHub reports it mergeable, while the checks & tests carry on

#### Scenario: Answer not yet settled

- **GIVEN** GitHub reports a pull request's mergeability as unknown when the run starts
- **WHEN** GitHub later reports it as mergeable
- **THEN** the conflict watch passes, having never acted on the unknown answer

### Requirement: A conflicted pull request stops its run

When the conflict watch finds that the pull request conflicts with its base, it SHALL fail with a reason that names the
conflict & says to rebase onto the base branch, & the rest of the run SHALL be cancelled. A conflicted pull request
SHALL NOT be reviewed or approved by that run.

#### Scenario: Base moves during the run

- **GIVEN** a pull request whose run has started
- **WHEN** another pull request merges into the base & this one now conflicts with it
- **THEN** the conflict watch fails saying the pull request conflicts with its base & must be rebased, & the run's
  checks, tests, reviews & approval are cancelled or never start

#### Scenario: Conflict resolved

- **GIVEN** a pull request whose run was stopped by a conflict
- **WHEN** its author rebases it onto the base & pushes
- **THEN** the new run checks, tests, reviews & approves it as normal

### Requirement: An unsettled answer fails the watch

When GitHub has not settled whether the pull request can merge within the conflict watch's time limit, the watch SHALL
fail as undetermined, saying so, rather than treat the pull request as mergeable or as conflicted.

#### Scenario: Never settles

- **GIVEN** GitHub keeps reporting a pull request's mergeability as unknown
- **WHEN** the conflict watch's time limit runs out
- **THEN** the watch fails as undetermined & no AI review is requested by that run

### Requirement: AI reviews wait for the conflict watch

A pull request run SHALL request no AI review until its checks, its tests & its conflict watch have all passed. A run
whose conflict watch fails SHALL consume no AI reviewer's time or tokens.

#### Scenario: Conflict found before the reviews

- **GIVEN** a pull request run whose checks & tests pass
- **WHEN** its conflict watch fails
- **THEN** no reviewer is asked to review & no review summary is posted by that run

#### Scenario: Release pull request

- **GIVEN** the release pull request, whose run skips its checks, tests & reviews
- **WHEN** a run starts for it
- **THEN** the conflict watch is skipped too
