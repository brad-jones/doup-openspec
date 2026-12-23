# Spec Delta

## ADDED Requirements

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
