# Spec Delta

## MODIFIED Requirements

### Requirement: Only mergeable pull requests are tested

The queue SHALL only test a queued pull request that targets the default branch, is not a draft, comes from this
repository, is approved, has passed its pull request checks & has no conflicts. A queued pull request that isn't ready
SHALL wait, & its queue status SHALL say what it waits for.

#### Scenario: Not yet approved

- **GIVEN** a queued pull request that has no approval yet
- **WHEN** the queue looks for work
- **THEN** it skips that pull request, & its queue status says it is waiting for approval

#### Scenario: Pull request from a fork

- **GIVEN** a pull request from a fork with auto-merge enabled
- **WHEN** the queue looks for work
- **THEN** it never tests it, & its queue status says pull requests from forks aren't accepted

#### Scenario: Checks still running

- **GIVEN** a queued, approved pull request with a pull request run on its head that is still going
- **WHEN** the queue looks for work
- **THEN** it skips that pull request, & its queue status says it is waiting for its checks

#### Scenario: Checks failed

- **GIVEN** a queued, approved pull request whose pull request runs on its head have all finished, & the one that
  finished last failed or was cancelled
- **WHEN** the queue looks for work
- **THEN** it skips that pull request, & its queue status says its checks didn't pass

#### Scenario: Two runs on one head, one cancelled

- **GIVEN** a queued, approved pull request with two pull request runs on its head, started by the same push, one of
  which was cancelled straight away while the other ran & passed, whichever of the two started first
- **WHEN** the queue looks for work
- **THEN** its checks count as passed, & while the other run was still going they counted as running, not cancelled

#### Scenario: A run re-run on the same head

- **GIVEN** a queued, approved pull request whose run on its head failed, & a maintainer re-ran it & the re-run passed
- **WHEN** the queue looks for work
- **THEN** its checks count as passed

### Requirement: The queue never stalls

After every test, pass or fail, & after every change that could make a pull request ready, the queue SHALL look for its
next pull request without waiting for someone to act. A pull request run finishing is such a change. The queue SHALL
also look periodically, so a missed event can't leave a ready pull request waiting.

#### Scenario: Next pull request after a failure

- **GIVEN** #41 & #42 queued & ready
- **WHEN** #41 fails
- **THEN** #42's test starts without anyone acting

#### Scenario: Pull request becomes ready

- **GIVEN** a queued pull request waiting for its checks
- **WHEN** its checks pass & it is approved
- **THEN** the queue picks it up without anyone acting

#### Scenario: Approved at the end of its run

- **GIVEN** a queued pull request whose own run approves it once its reviewers are happy
- **WHEN** that run finishes
- **THEN** the queue looks for work straight away, rather than at its next periodic look

### Requirement: Every open pull request shows where it stands

Every open pull request into `master` SHALL have a queue status that says where it stands: being tested, its place in
the queue & who is ahead of it, what it is waiting for, passed, or failed & why. A pull request that conflicts with
`master` SHALL say so, whether or not it is queued.

#### Scenario: Not queued

- **GIVEN** an open pull request without auto-merge, that isn't a draft & doesn't conflict with `master`
- **WHEN** the queue updates its statuses
- **THEN** its queue status is waiting, saying auto-merge isn't enabled

#### Scenario: Conflicted & queued

- **GIVEN** a queued pull request that conflicts with `master`
- **WHEN** the queue updates its statuses
- **THEN** its queue status says it conflicts with `master` & must be rebased

#### Scenario: Conflicted & not queued

- **GIVEN** an open pull request without auto-merge that conflicts with `master`, eg: one whose run was stopped when
  `master` moved
- **WHEN** the queue updates its statuses
- **THEN** its queue status says it conflicts with `master` & must be rebased, not that auto-merge isn't enabled
