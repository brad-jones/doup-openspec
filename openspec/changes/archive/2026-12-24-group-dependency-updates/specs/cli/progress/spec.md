# Spec Delta

## MODIFIED Requirements

### Requirement: A small run shows each action being carried out

For a run of at most 5 repos, the region SHALL show, below the row of a repo in execute, a row per action being carried
out, naming it, with its step & how long it has been carried out. A grouped update SHALL be named by its group & kind.
While a tool runs for it or its plugin logs, a row below that SHALL show the tool's command, if any, & the action's
latest output line. Actions waiting their turn SHALL get no row.

#### Scenario: Tool running

- **GIVEN** a run of 1 repo applying an update of `golang.org/x/text` to `v0.45.0`, whose plugin runs `go mod tidy`,
  which last wrote `go: downloading golang.org/x/mod v0.31.0`
- **WHEN** the region is drawn
- **THEN** a row names `golang.org/x/text` & `v0.45.0` with the apply step & how long it has been carried out, & the row
  below it shows `go mod tidy` & `go: downloading golang.org/x/mod v0.31.0`

#### Scenario: Pushing

- **GIVEN** an update being pushed
- **WHEN** the region is drawn
- **THEN** its row shows the push step, & there is no row below it

#### Scenario: Queued

- **GIVEN** an update planned but waiting its turn to be applied
- **WHEN** the region is drawn
- **THEN** it has no row, & is counted as queued on its repo's row

#### Scenario: More actions than fit

- **GIVEN** a terminal too short for every action being carried out
- **WHEN** the region is drawn
- **THEN** it shows the actions that fit, then how many more are being carried out

#### Scenario: Grouped update

- **GIVEN** group `golang-x`'s `next` grouped update being applied
- **WHEN** the region is drawn
- **THEN** its row names `group golang-x` & `next`
