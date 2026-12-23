# agent-skills/watch-pr Specification

## Purpose

Defines how the `watch-pr` agent skill takes local work to a green, reviewed pull request, & how it reacts to what CI &
the reviewers report, without ever merging the pull request itself.

## Requirements

### Requirement: A conflicted pull request is rebased, not fixed

When the pull request's run reports that it conflicts with its base, whether through its conflict watch, its check
before the reviews, or its approval, the skill SHALL rebase the branch onto the latest base branch, resolve the
conflicts, verify the result with the repo's own checks & push it without overwriting work it hasn't seen. It SHALL NOT
treat the conflict as a code failure to fix, nor merge the base into the branch.

#### Scenario: Run reports a conflict

- **GIVEN** the skill is waiting on a pull request's checks
- **WHEN** the run fails saying the pull request conflicts with its base
- **THEN** the skill rebases the branch onto the latest base branch, resolves the conflicts, verifies, pushes, & waits
  for the new run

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
