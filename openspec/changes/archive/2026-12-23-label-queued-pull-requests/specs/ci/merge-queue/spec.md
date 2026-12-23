# Spec Delta

## ADDED Requirements

### Requirement: Queued pull requests on their way to merging carry a label

A queued pull request SHALL carry the `will-merge` label while it needs nobody to act for it to merge, once its tests
pass: while it is being tested, has passed, waits its turn, or waits only for its running checks to finish or for GitHub
to settle whether it conflicts. The queue SHALL remove it from any other pull request the next time it runs.

#### Scenario: Queued & ready

- **GIVEN** an approved pull request whose checks passed, with no unresolved threads & no conflicts
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it carries the `will-merge` label

#### Scenario: Queued while its checks run

- **GIVEN** a queued, approved pull request whose checks are still running
- **WHEN** the queue updates its labels
- **THEN** it carries the `will-merge` label, & its queue status says it is waiting for checks

#### Scenario: Queued while GitHub checks for conflicts

- **GIVEN** a queued, approved pull request whose checks passed, & GitHub hasn't settled yet whether it conflicts
- **WHEN** the queue updates its labels
- **THEN** it carries the `will-merge` label, & its queue status says GitHub is checking for conflicts

#### Scenario: Auto-merge enabled by someone else

- **GIVEN** a login that isn't allowed
- **WHEN** it enables auto-merge on a pull request
- **THEN** the pull request doesn't carry the `will-merge` label

#### Scenario: Release pull request with auto-merge

- **GIVEN** the release pull request
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `will-merge` label, as the queue never tests it

#### Scenario: Pull request from a fork

- **GIVEN** a pull request from a fork
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `will-merge` label, as the queue never accepts it

### Requirement: A queued pull request that needs attention has no label

A queued pull request SHALL NOT carry the `will-merge` label while it needs someone to act before it can merge: while it
is a draft, isn't approved, has unresolved review threads, conflicts with `master`, has no checks run on its head, or
its checks finished without passing.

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

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** `master` moves & the pull request now conflicts with it
- **THEN** it loses the label, & its queue status says it conflicts with `master` & must be rebased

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
fix it turns its auto-merge off, so it is labelled again only once it is queued again.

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

### Requirement: Leaving the queue removes the label

When a pull request leaves the queue, for any reason, the queue SHALL remove its `will-merge` label, including when the
pull request merges or is closed.

#### Scenario: Auto-merge turned off by hand

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** a maintainer disables its auto-merge
- **THEN** it no longer carries the label

#### Scenario: Pushed to

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** its author pushes a new commit, turning its auto-merge off
- **THEN** it no longer carries the label

#### Scenario: Fails in the queue

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** it fails in the queue, or passes but doesn't merge in time
- **THEN** its auto-merge is off & it no longer carries the label

#### Scenario: Merged

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** it passes the queue & auto-merge merges it
- **THEN** the merged pull request no longer carries the label

#### Scenario: Closed

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** it is closed without merging
- **THEN** the closed pull request no longer carries the label

#### Scenario: Retargeted away from master

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** its base is changed to a branch other than `master`
- **THEN** the queue removes the label the next time it runs

### Requirement: The label only shows the queue

The `will-merge` label SHALL NOT change what the queue does: adding it SHALL NOT queue a pull request & removing it
SHALL NOT unqueue one. The next time the queue runs, it SHALL put the label back on a pull request that qualifies for
it, & take it off one that doesn't.

#### Scenario: Label added by hand

- **GIVEN** an open pull request without auto-merge
- **WHEN** someone adds the `will-merge` label to it
- **THEN** it doesn't enter the queue, its queue status still says auto-merge isn't enabled, & the queue removes the
  label the next time it runs

#### Scenario: Label removed by hand

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** someone removes the label
- **THEN** it keeps its place in the queue, & the queue puts the label back the next time it runs

### Requirement: The label follows the queue promptly

The label SHALL be updated within about a minute of any pull request event that wakes the queue, eg: auto-merge being
enabled or disabled, a draft being marked ready or converted, a pull request closing, or its checks finishing, even
while another pull request is being tested. Changes no event announces, eg: a person approving or resolving a thread,
SHALL be reflected the next time the queue runs.

#### Scenario: Queued while another is tested

- **GIVEN** the queue is testing #41, & #42 is approved with no threads or conflicts
- **WHEN** `brad-jones` enables auto-merge on #42
- **THEN** #42 carries the `will-merge` label within about a minute, before #41's test ends

### Requirement: A label failure never affects the queue

A failure to read which pull requests carry the `will-merge` label, or to add or remove it, SHALL NOT stop the queue,
delay a test or change any queue status. The labels SHALL be corrected the next time the queue runs.

#### Scenario: Reading the labels fails

- **GIVEN** queued pull requests, one of them ready
- **WHEN** reading which pull requests carry the `will-merge` label fails, eg: GitHub's API errors
- **THEN** the queue still updates every queue status & tests the ready pull request, & changes no label that time

#### Scenario: Labelling fails

- **GIVEN** a queued pull request that qualifies for the label
- **WHEN** adding its `will-merge` label fails, eg: GitHub's API errors
- **THEN** the queue still updates every queue status & still tests the next pull request, & adds the label the next
  time it runs
