# agent-skills/watch-pr Specification

## Purpose

Defines how the `watch-pr` agent skill takes local work to a green, reviewed pull request, & how it reacts to what CI &
the reviewers report, without ever merging the pull request itself.

## Requirements

### Requirement: A conflicted pull request is rebased, not fixed

When the pull request conflicts with its base, whether its check before the reviews or its approval says so, or its run
was stopped & its queue status or GitHub says it conflicts, the skill SHALL rebase the branch onto the latest base
branch, resolve the conflicts, verify the result with the repo's own checks & push it without overwriting work it hasn't
seen. It SHALL NOT treat the conflict as a code failure to fix, nor merge the base into the branch.

#### Scenario: Run reports a conflict

- **GIVEN** the skill is waiting on a pull request's checks
- **WHEN** the run fails saying the pull request conflicts with its base
- **THEN** the skill rebases the branch onto the latest base branch, resolves the conflicts, verifies, pushes, & waits
  for the new run

#### Scenario: Run stopped because the base moved

- **GIVEN** the skill is waiting on a pull request's checks
- **WHEN** the run is cancelled, & the pull request's queue status or GitHub says it conflicts with its base
- **THEN** the skill treats the cancelled checks as no failure of the code, & rebases, verifies & pushes as for any
  conflict

#### Scenario: Run cancelled without a conflict

- **GIVEN** the skill is waiting on a pull request's checks
- **WHEN** the run is cancelled, & once GitHub has settled whether the pull request can merge, neither it nor the queue
  status says the pull request conflicts
- **THEN** the skill doesn't rebase, & stops & tells the user the run was cancelled

#### Scenario: Cancelled run, answer not yet settled

- **GIVEN** the skill finds the pull request's run cancelled
- **WHEN** GitHub still reports its mergeability as unknown
- **THEN** the skill waits, for a while, for a settled answer before deciding whether to rebase, & stops & tells the
  user if GitHub never settles it

#### Scenario: Conflicts it can't resolve confidently

- **GIVEN** a rebase whose conflicts the skill can't resolve with confidence
- **WHEN** it reaches them
- **THEN** it aborts the rebase, pushes nothing, & stops & reports the conflicting files to the user

### Requirement: No checks on a conflicted pull request means rebase

When no checks appear for the pull request after a push & GitHub reports that it conflicts with its base, the skill
SHALL handle it as a conflict (rebase, verify & push) rather than stop because the pull request has no checks.

#### Scenario: Run never started

- **GIVEN** a push to a pull request that already conflicts with its base, so no run starts for it
- **WHEN** the skill finds no checks & GitHub reports the pull request as conflicting
- **THEN** the skill rebases the branch onto the latest base branch & pushes, & a run starts for the new head

#### Scenario: No checks & not conflicting

- **GIVEN** a push after which no checks appear
- **WHEN** GitHub does not report the pull request as conflicting
- **THEN** the skill stops & tells the user the pull request has no checks, as before

### Requirement: A rebase counts as a turn

Each rebase SHALL count as one of the skill's limited turns. When the same pull request needs rebasing again on the
skill's next turn, because the base moved again, the skill SHALL carry on rather than treat it as going in circles.

#### Scenario: Base keeps moving

- **GIVEN** the skill rebased a pull request on its last turn
- **WHEN** the new run reports a conflict again because the base moved again
- **THEN** the skill rebases again & counts another turn, stopping only when its turns run out

### Requirement: The queue status isn't waited on

While waiting for a pull request's CI, the skill SHALL ignore the merge queue's status, which stays waiting until a
maintainer queues the pull request. CI SHALL count as finished when every other check has finished.

#### Scenario: Green but not queued

- **GIVEN** a pull request whose checks, reviews & approval are done, & whose queue status says auto-merge isn't enabled
- **WHEN** the skill waits for CI
- **THEN** it treats CI as finished & reads the outcome, rather than waiting on the queue status

### Requirement: The skill never queues a pull request

The skill SHALL NOT enable auto-merge on a pull request, as enabling it is a maintainer's decision to queue it. When a
pull request is green & approved, the skill SHALL report it as ready to be queued.

#### Scenario: Ready to queue

- **GIVEN** a pull request that is green & approved on its head commit
- **WHEN** the skill stops
- **THEN** auto-merge is still off, & the skill's report says the pull request is ready for a maintainer to enable
  auto-merge, & that its end to end tests run in the queue

### Requirement: Watching a queued pull request is optional

When the user asks the skill to see the pull request through the queue, & a maintainer has enabled auto-merge, the skill
SHALL keep watching the queue status until the pull request merges or fails in the queue. A failure SHALL be handled
like a failed check: read the failed run, fix the cause & push.

#### Scenario: Merged through the queue

- **GIVEN** the user asked the skill to see the pull request through the queue, & it is queued
- **WHEN** the queue passes it & it merges
- **THEN** the skill stops & reports the pull request as merged

#### Scenario: Fails in the queue

- **GIVEN** the user asked the skill to see the pull request through the queue, & it is queued
- **WHEN** the queue reports it as failed
- **THEN** the skill reads the run the queue status links to, fixes the cause & pushes, waits for CI as usual, & then
  stops, reporting that a maintainer must enable auto-merge again

#### Scenario: Not asked to watch the queue

- **GIVEN** the user didn't ask the skill to see the pull request through the queue
- **WHEN** the pull request is green & approved
- **THEN** the skill stops, whether or not the pull request is queued
