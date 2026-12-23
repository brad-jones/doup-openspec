# Spec Delta

## ADDED Requirements

### Requirement: List new pull requests

`listNewPrs` SHALL return every pull request of the configured repository, whatever its state, whose head branch is in
that repository & starts with the given prefix, & that GitHub says was created at or after the given time. It SHALL read
GitHub's pull requests newest first & stop reading at the first one created before that time.

#### Scenario: Stops at older pull requests

- **GIVEN** 250 pull requests, of which the 3 newest were created after the given time
- **WHEN** `listNewPrs` is called
- **THEN** those of the 3 from branches under the prefix are returned, & only the first page is read

#### Scenario: The hour spans pages

- **GIVEN** 150 pull requests created after the given time, then 100 older ones
- **WHEN** `listNewPrs` is called
- **THEN** those of the 150 from branches under the prefix are returned, from the first two pages, & the third page
  isn't read

#### Scenario: Merged & closed

- **GIVEN** a pull request from `doup/cargo/serde` created after the given time & since merged, & one from
  `doup/cargo/tokio` created after it & closed without merging
- **WHEN** `listNewPrs` is called with `doup/`
- **THEN** both are returned

#### Scenario: Pull request from a fork

- **GIVEN** a new pull request from a fork's `doup/cargo/serde`
- **WHEN** `listNewPrs` is called with `doup/`
- **THEN** it isn't returned
