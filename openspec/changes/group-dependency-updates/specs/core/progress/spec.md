# Spec Delta

## MODIFIED Requirements

### Requirement: An update reports its steps

An update SHALL report each step it enters, in order: adding its worktree, starting its plugin's container, applying,
committing, pushing, fetching release notes & creating or updating its pull request. A grouped update SHALL report
starting a container for each ecosystem plugin it uses, & applying for each of its updates, before committing. A step
that fails SHALL be the last reported before the action's end. A close or a deletion SHALL report no steps.

#### Scenario: Applied update

- **WHEN** an update is applied & its pull request created
- **THEN** its steps are reported in that order, between its start & its end

#### Scenario: Apply fails

- **GIVEN** a plugin that fails to apply an update
- **WHEN** the update is executed
- **THEN** its last step is applying, then it is reported finished as failed

#### Scenario: Grouped update

- **GIVEN** a grouped update holding one update from `bun` & two from `go`
- **WHEN** it is applied & its pull request created
- **THEN** it reports adding its worktree, starting `bun`'s container, applying, starting `go`'s container, applying
  twice, then committing, pushing, fetching release notes & creating its pull request
