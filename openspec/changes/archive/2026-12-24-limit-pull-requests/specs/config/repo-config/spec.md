# Spec Delta

## ADDED Requirements

### Requirement: Pull request limits

A repo config SHALL have an optional `pull_requests` object with optional limits `max_open` (default `10`) &
`max_new_per_hour` (default `0`), with the defaults shown. Each limit SHALL be a whole number, `0` or more, & `0` SHALL
turn that limit off. A missing limit SHALL get its default in the merged view.

#### Scenario: Defaults filled in

- **WHEN** a repo config has no `pull_requests`
- **THEN** the merged view has `pull_requests.max_open: 10` & `pull_requests.max_new_per_hour: 0`

#### Scenario: One limit set

- **WHEN** a repo config has `pull_requests: { max_new_per_hour: 2 }`
- **THEN** the merged view has `max_open: 10` & `max_new_per_hour: 2`

#### Scenario: Turned off

- **WHEN** a repo config has `pull_requests: { max_open: 0 }`
- **THEN** the config is valid & `max_open` is `0`, so doup opens as many pull requests as it has updates

#### Scenario: Negative rejected

- **WHEN** `pull_requests.max_open` is `-1`
- **THEN** loading fails with a schema error at `/pull_requests/max_open`

#### Scenario: Unknown key rejected

- **WHEN** `pull_requests` has `max_hourly: 2`
- **THEN** loading fails with a schema error at `/pull_requests/max_hourly`

#### Scenario: Set from the env

- **WHEN** `DOUP_REPO_PULL_REQUESTS__MAX_OPEN=5` is set
- **THEN** every repo's merged `pull_requests.max_open` is `5`
