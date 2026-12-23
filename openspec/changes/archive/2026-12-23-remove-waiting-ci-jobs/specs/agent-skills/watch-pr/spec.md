# Spec Delta

## MODIFIED Requirements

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
