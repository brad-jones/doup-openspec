# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: The hour's new pull requests are observed when an hourly limit is set

When the repo's `pull_requests.max_new_per_hour` is above `0` & the run can open pull requests (it isn't a rebase),
observing SHALL also list the pull requests from `doup/` branches created since the start of the current UTC hour,
whatever their state. Otherwise they SHALL NOT be listed.

#### Scenario: This hour's pull requests

- **GIVEN** `max_new_per_hour: 2`, a run at 10:20 UTC, & doup pull requests created at 09:59 & at 10:05 UTC, the second
  since merged
- **WHEN** the repo is updated
- **THEN** reconciliation counts one pull request created this hour

#### Scenario: Listing new pull requests fails

- **GIVEN** `max_new_per_hour: 2` & a platform plugin whose `listNewPrs` fails
- **WHEN** the repo is updated
- **THEN** the repo fails with an observe error, & no action is executed

#### Scenario: Hourly limit off

- **GIVEN** `max_new_per_hour: 0` & a platform plugin whose `listNewPrs` fails
- **WHEN** the repo is updated
- **THEN** the hour's pull requests aren't listed, & the repo doesn't fail for it

#### Scenario: A rebase doesn't count

- **GIVEN** `max_new_per_hour: 2`
- **WHEN** one doup pull request is rebuilt with `doup rebase`
- **THEN** the hour's pull requests aren't listed
