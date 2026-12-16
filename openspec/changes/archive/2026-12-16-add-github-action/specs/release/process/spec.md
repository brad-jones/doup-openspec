# Spec Delta

## ADDED Requirements

### Requirement: The release pull request carries the GitHub Action

The release pull request SHALL commit the GitHub Action's build, so that merging it puts a runnable action in the commit
the release's tag points to. The build SHALL be the one its run made with the version being released, & SHALL NOT be
rebuilt. No other commit SHALL change the action's build.

#### Scenario: Pull request contents

- **WHEN** the release pull request for `0.2.0` is opened
- **THEN** it commits the GitHub Action's build, made with version `0.2.0`, as well as changing `CHANGELOG.md`

#### Scenario: Refreshed by a later push

- **GIVEN** an open release pull request for `0.2.0`
- **WHEN** a `feat` commit is pushed to master & passes
- **THEN** the pull request's action build is the one made from that commit, with version `0.3.0`

#### Scenario: Building locally

- **WHEN** a developer builds the action in their checkout
- **THEN** no file tracked by git changes

## MODIFIED Requirements

### Requirement: A release publishes exactly what was built for it

A release SHALL publish the artifacts built & tested for its pull request, & SHALL NOT rebuild them. Before publishing
anything, it SHALL check that those artifacts report the version being released, & that the merged commit holds the
GitHub Action built with that version, & fail without publishing anything if they don't.

#### Scenario: Published bytes are the tested bytes

- **WHEN** the release pull request is merged
- **THEN** each published archive is byte for byte the one its pull request's build produced & tested

#### Scenario: Version mismatch

- **GIVEN** artifacts that report a version other than the release pull request's
- **WHEN** the release pull request is merged
- **THEN** the release fails & nothing is published

#### Scenario: Artifacts no longer available

- **GIVEN** the artifacts built for the release pull request have expired
- **WHEN** it is merged
- **THEN** the release fails & nothing is published

#### Scenario: Action missing from the merged commit

- **GIVEN** a merged release pull request whose commit doesn't hold the GitHub Action
- **WHEN** the release runs
- **THEN** the release fails & nothing is published

#### Scenario: Action built with another version

- **GIVEN** a merged release pull request for `0.2.0` whose action was built with version `0.1.1`
- **WHEN** the release runs
- **THEN** the release fails & nothing is published
