# Spec Delta

## ADDED Requirements

### Requirement: List new pull requests

`listNewPrs` SHALL return every pull request, open, closed or merged, whose head branch starts with a given prefix &
that was created at or after a given time. The time SHALL be given in RFC 3339 form.

#### Scenario: Since a time

- **GIVEN** pull requests from `doup/cargo/serde` created at 09:59, from `doup/cargo/tokio` created at 10:05 & since
  merged, & from `feature/x` created at 10:10
- **WHEN** `listNewPrs` is called with `doup/` & `10:00`
- **THEN** it returns only the one from `doup/cargo/tokio`

#### Scenario: Created exactly at the time

- **WHEN** a pull request from `doup/cargo/serde` was created exactly at the given time
- **THEN** `listNewPrs` returns it

#### Scenario: Invalid time

- **WHEN** `listNewPrs` is called with a time that isn't in RFC 3339 form
- **THEN** it fails with an "invalid input" error
