# Spec Delta

## MODIFIED Requirements

### Requirement: Existing doup work is observed

Before reconciling, the repo's `doup/` branches SHALL be inspected (each branch's tip, the authors of its own commits &
whether it is behind the default branch), its open pull requests from `doup/` branches listed, the pull requests closed
without merging on the branches of every available update listed, & the pull requests from `doup/` branches created
since the start of the current UTC hour listed, whatever their state.

#### Scenario: Observed

- **GIVEN** a repo with a `doup/` branch, an open doup pull request & a closed one
- **WHEN** the repo is updated
- **THEN** reconciliation sees the branch with its tip, authors & whether it is behind, & both pull requests

#### Scenario: This hour's pull requests

- **GIVEN** a run at 10:20 UTC, & doup pull requests created at 09:59 & at 10:05 UTC, the second since merged
- **WHEN** the repo is updated
- **THEN** reconciliation counts one pull request created this hour

#### Scenario: Listing new pull requests fails

- **GIVEN** a platform plugin whose `listNewPrs` fails
- **WHEN** the repo is updated
- **THEN** the repo fails with an observe error, & no action is executed

### Requirement: A run is successful only without errors

A repo SHALL be successful when it has no error, no dependency error & no failed action. A run SHALL be successful when
every repo is. The report SHALL list the repos that weren't. An update deferred by a pull request limit is a skipped
action, never a failed one.

#### Scenario: One failed action

- **GIVEN** a run where every action succeeds except one push
- **WHEN** the run ends
- **THEN** the run isn't successful, & the repo of the failed push is listed as failed

#### Scenario: Deferred updates

- **GIVEN** a repo whose limits defer 5 of its updates, & whose other actions all succeed
- **WHEN** the run ends
- **THEN** the 5 updates are reported as skipped with their reasons, & the run is successful
