# Spec Delta

## ADDED Requirements

### Requirement: Every release's tag is a GitHub Action

The commit each release's tag points to SHALL hold the GitHub Action, used from the repo's root & built with that
release's version, ready to run with no build step. A workflow SHALL be able to use it by that tag or by that commit's
SHA.

#### Scenario: Used by tag

- **GIVEN** release `0.2.0`
- **WHEN** a workflow step uses `brad-jones/doup-openspec@v0.2.0`
- **THEN** the action runs, with nothing built first, & runs doup `0.2.0`

#### Scenario: Used by SHA

- **GIVEN** release `0.2.0`, whose tag points to commit `abc123...`
- **WHEN** a workflow step uses `brad-jones/doup-openspec@abc123...`
- **THEN** the action runs doup `0.2.0`
