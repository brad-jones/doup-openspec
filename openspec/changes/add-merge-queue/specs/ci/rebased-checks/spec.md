# Spec Delta

## MODIFIED Requirements

### Requirement: Fast & full tiers

The checks SHALL run in one of two tiers. The fast tier SHALL lint & run the unit & integration tests. The full tier
SHALL run everything the fast tier does, plus the end to end tests on every supported platform.

#### Scenario: Fast tier

- **WHEN** the checks run in the fast tier
- **THEN** lint, unit & integration tests run, & no end to end test runs

#### Scenario: Full tier

- **WHEN** the checks run in the full tier
- **THEN** lint, unit & integration tests run, & the end to end tests run on every platform the pull request checks
  cover

#### Scenario: Pull request push

- **WHEN** a pull request is pushed
- **THEN** its checks run in the fast tier, & no end to end test runs for that push

#### Scenario: Merge queue

- **WHEN** the merge queue tests a pull request
- **THEN** its checks run in the full tier, so no pull request that changes code merges without its end to end tests
  passing on the `master` it merges into
