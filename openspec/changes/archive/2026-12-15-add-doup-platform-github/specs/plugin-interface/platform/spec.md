# Spec Delta

## MODIFIED Requirements

### Requirement: List closed pull requests

`listClosedPrs` SHALL return every pull request closed without being merged whose head branch is exactly one of the
given branches. A merged pull request SHALL NOT be returned.

#### Scenario: Exact branches

- **GIVEN** closed, unmerged pull requests from `doup/cargo/serde` & `doup/cargo/serde-json`
- **WHEN** `listClosedPrs` is called with `["doup/cargo/serde"]`
- **THEN** it returns only the one from `doup/cargo/serde`

#### Scenario: Merged pull request

- **GIVEN** a pull request from `doup/cargo/serde` that was merged, & another from it that was closed without merging
- **WHEN** `listClosedPrs` is called with `["doup/cargo/serde"]`
- **THEN** it returns only the one closed without merging
