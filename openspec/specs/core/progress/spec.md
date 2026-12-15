# core/progress Specification

## Purpose

Defines the typed progress events an update run reports as it goes, so a user interface can show live progress without
depending on log messages, which stay purely diagnostic.

## Requirements

### Requirement: A run reports progress to an optional observer

A run SHALL be able to be given an observer, which it SHALL tell of its progress through typed events. A run without an
observer SHALL behave exactly as one with an observer that ignores every event.

#### Scenario: No observer

- **WHEN** a run is made without an observer
- **THEN** it updates every repo & returns its report as usual

### Requirement: Events cover the whole run

A run SHALL report:

- its start, with the number of repos;
- each repo starting, & each stage it enters;
- each update found available;
- each branch inspected with git;
- each action planned & each action finished, with its outcome;
- each repo finishing, with its outcome;
- its end.

#### Scenario: One update

- **GIVEN** a run with one repo & one update available
- **WHEN** it is made with an observer
- **THEN** the observer is told of the run's start, the repo's start & stages, the available update, the planned create,
  its outcome, the repo's end & the run's end

### Requirement: Events identify their repo

Every event about a repo SHALL identify that repo by its index & its origin, its password redacted, so that events from
repos updated at once can be told apart.

#### Scenario: Interleaved repos

- **GIVEN** two repos updated at once
- **WHEN** their events interleave
- **THEN** every event about a repo names its index & origin

### Requirement: Events arrive in order, one at a time

The observer SHALL never be called concurrently, so it needs no locking of its own. A repo's events SHALL arrive in the
order they happened: its start first, its stages in pipeline order, & its end last. The run's start SHALL be the first
event & its end the last.

#### Scenario: Ordered stages

- **WHEN** a repo is updated
- **THEN** the observer gets its start, then its stages in pipeline order, then its end, & never two calls at once

### Requirement: Git branch inspection reports its progress

When branches are inspected with git, each branch SHALL be reported as it starts & as it finishes, with how many of the
repo's branches have been inspected so far & how many there are. Branches inspected by the platform SHALL NOT be
reported one by one.

#### Scenario: Three branches

- **GIVEN** a platform without branch inspection & a repo with three `doup/` branches
- **WHEN** the repo is updated
- **THEN** each branch is reported starting & finishing, the last finishing as 3 of 3

### Requirement: Actions are reported with their reasons

Each action planned SHALL be reported with what it is & its reason, & each action finished with its outcome: done (with
the pull request's URL), failed (with its error), skipped or not attempted. In a dry run actions SHALL be planned but
never reported as finished.

#### Scenario: Dry run

- **WHEN** a dry run plans a create
- **THEN** the observer is told of the planned create & its reason, & of no finished action

### Requirement: Events hold no secrets

No event SHALL hold a secret's value, a credential or a URL's password.

#### Scenario: Origin with a token

- **GIVEN** a repo whose `origin` is `https://user:token@github.com/acme/app.git`
- **WHEN** its events are reported
- **THEN** its origin is `https://user@github.com/acme/app.git` in every event
