# Spec Delta

## ADDED Requirements

### Requirement: Queued pull requests carry a label

Every queued pull request SHALL carry the `queued` label, whether it is being tested, has passed, waits its turn or
waits for something else, eg: approval. No other pull request SHALL carry it: not one without auto-merge, not one whose
auto-merge an allowed login didn't enable, not the release pull request & not one from a fork.

#### Scenario: Queued & waiting for approval

- **GIVEN** a pull request that isn't approved yet
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it carries the `queued` label, & its queue status says it is waiting for approval

#### Scenario: Auto-merge enabled by someone else

- **GIVEN** a login that isn't allowed
- **WHEN** it enables auto-merge on a pull request
- **THEN** the pull request doesn't carry the `queued` label

#### Scenario: Release pull request with auto-merge

- **GIVEN** the release pull request
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `queued` label, as the queue never tests it

#### Scenario: Pull request from a fork

- **GIVEN** a pull request from a fork
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `queued` label, as the queue never accepts it

### Requirement: Leaving the queue removes the label

When a pull request leaves the queue, for any reason, the queue SHALL remove its `queued` label, including when the pull
request merges or is closed.

#### Scenario: Auto-merge turned off by hand

- **GIVEN** a queued pull request carrying the `queued` label
- **WHEN** a maintainer disables its auto-merge
- **THEN** it no longer carries the label

#### Scenario: Pushed to

- **GIVEN** a queued pull request carrying the `queued` label
- **WHEN** its author pushes a new commit, turning its auto-merge off
- **THEN** it no longer carries the label

#### Scenario: Fails in the queue

- **GIVEN** a queued pull request carrying the `queued` label
- **WHEN** it fails in the queue, or passes but doesn't merge in time
- **THEN** its auto-merge is off & it no longer carries the label

#### Scenario: Merged

- **GIVEN** a queued pull request carrying the `queued` label
- **WHEN** it passes the queue & auto-merge merges it
- **THEN** the merged pull request no longer carries the label

#### Scenario: Closed

- **GIVEN** a queued pull request carrying the `queued` label
- **WHEN** it is closed without merging
- **THEN** the closed pull request no longer carries the label

#### Scenario: Retargeted away from master

- **GIVEN** a queued pull request carrying the `queued` label
- **WHEN** its base is changed to a branch other than `master`
- **THEN** the queue removes the label the next time it runs

### Requirement: The label only shows the queue

The `queued` label SHALL NOT change what the queue does: adding it SHALL NOT queue a pull request & removing it SHALL
NOT unqueue one. The next time the queue runs, it SHALL put the label back on a queued pull request it was removed from,
& take it off a pull request that isn't queued.

#### Scenario: Label added by hand

- **GIVEN** an open pull request without auto-merge
- **WHEN** someone adds the `queued` label to it
- **THEN** it doesn't enter the queue, its queue status still says auto-merge isn't enabled, & the queue removes the
  label the next time it runs

#### Scenario: Label removed by hand

- **GIVEN** a queued pull request
- **WHEN** someone removes its `queued` label
- **THEN** it keeps its place in the queue, & the queue puts the label back the next time it runs

### Requirement: The label follows the queue promptly

The label SHALL be added or removed within about a minute of auto-merge being enabled or disabled on a pull request, or
of it merging or being closed, even while another pull request is being tested. Any other change, eg: to the allowed
logins or a pull request's base, SHALL be reflected the next time the queue runs. A failure to add or remove the label
SHALL NOT stop the queue or change any queue status, & SHALL be corrected the next time the queue runs.

#### Scenario: Queued while another is tested

- **GIVEN** the queue is testing #41
- **WHEN** `brad-jones` enables auto-merge on #42
- **THEN** #42 carries the `queued` label within about a minute, before #41's test ends

#### Scenario: Labelling fails

- **GIVEN** a queued pull request
- **WHEN** adding its `queued` label fails, eg: GitHub's API errors
- **THEN** the queue still updates every queue status & still tests the next pull request, & adds the label the next
  time it runs
