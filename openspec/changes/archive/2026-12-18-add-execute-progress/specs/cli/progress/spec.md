# Spec Delta

## MODIFIED Requirements

### Requirement: A small run shows a row per repo & pull

For a run of at most 5 repos, the region SHALL show a row per repo in progress, with its stage, what it's doing in it
(how many dependencies of how many are looked up, how many branches of how many are inspected, or how many of its
actions are done of how many, failed & waiting their turn) & how long it has taken, a row per pull in progress with its
parts downloading, & a summary line of how many repos are done & failed.

#### Scenario: Lookup

- **GIVEN** a run of 2 repos, one looking up 23 of 40 dependencies
- **WHEN** the region is drawn
- **THEN** that repo's row shows its lookup stage & 23 of 40

#### Scenario: Execute

- **GIVEN** a run of 1 repo in execute with 15 actions, 3 done, 1 failed, 2 being carried out & 9 waiting their turn
- **WHEN** the region is drawn
- **THEN** the repo's row shows its execute stage, 4 of 15 actions, 1 failed & 9 queued

#### Scenario: Pull with parts

- **GIVEN** a run of 1 repo waiting on an image whose parts are downloading
- **WHEN** the region is drawn
- **THEN** the image has a row with its bytes so far, & each part downloading has a row with its bytes of its size, or
  just its bytes when its size is unknown

#### Scenario: Many parts

- **GIVEN** an image with more parts downloading than fit
- **WHEN** the region is drawn
- **THEN** it shows some parts' rows, then how many more are downloading & how many are complete

#### Scenario: More repos than fit

- **GIVEN** a terminal too short for every repo in progress
- **WHEN** the region is drawn
- **THEN** it shows the repos that fit, then how many more are in progress

### Requirement: A large run shows a single summary line

For a run of 6 repos or more, the region SHALL be a single line summing up the run: how many repos are done of how many,
& failed, the bytes pulled so far, how many repos are in each stage, how many actions are done of how many & how many
are applying, otherwise being carried out & waiting their turn, & how long the run has taken.

#### Scenario: Eight repos

- **GIVEN** a run of 8 repos, 1 done, 2 in lookup & 2 in clone, & an image being pulled
- **WHEN** the region is drawn
- **THEN** it is one line saying 1 of 8 repos is done, the bytes pulled, 2 repos in lookup & 2 in clone

#### Scenario: Eight repos executing

- **GIVEN** a run of 8 repos, 4 in execute with 32 actions, 2 done, 2 applying, 1 pushing & 27 waiting their turn
- **WHEN** the region is drawn
- **THEN** it is one line saying 4 repos are in execute, 2 of 32 actions are done, 2 applying, 1 other & 27 queued

### Requirement: Plain progress is a structured record per event

Plain progress SHALL write a record per progress event, in the log format: a timestamped human record, or a JSON record
with JSON logs. Each SHALL have a time, a level (error for a failure, warn for a branch that couldn't be compared or a
tool that didn't exit with code 0, info otherwise), a message naming the event, & its details as attributes. A JSON
record SHALL also name its event in an attribute.

#### Scenario: CI

- **GIVEN** standard error isn't a terminal
- **WHEN** `doup update` finds an update
- **THEN** standard error has a record with a timestamp, `INFO`, `update available` & the repo, plugin, dependency,
  current & next versions as attributes

#### Scenario: JSON

- **WHEN** `doup update --log-format json` finds an update
- **THEN** standard error has a JSON object with its time, level, message, event & the update's details

#### Scenario: Failed action

- **WHEN** an action fails in a plain run
- **THEN** its record has the level error & the error as an attribute

#### Scenario: Tool finished

- **WHEN** a tool run for an update exits with code 1 in a plain run
- **THEN** standard error has a `tool finished` record at warn, with the repo, action, image, command, exit code & how
  long it took in milliseconds as attributes

#### Scenario: Action started

- **WHEN** an update starts being carried out in a plain run
- **THEN** standard error has an `action started` record at info, with the repo & action as attributes

### Requirement: Plain progress skips the noise

Plain progress SHALL write no record for a branch starting to be inspected, a task's updates, a task's child tasks, a
task done for one repo, eg: looking up its versions, an action's steps, a tool starting or an output line. A top level
task of no one repo, eg: a pull, SHALL get a record when it starts & one when it finishes, naming it & saying whether it
succeeded or failed & why.

#### Scenario: Image pulled

- **GIVEN** a plugin image that isn't present
- **WHEN** `doup update` is run with plain progress
- **THEN** there is a record when its pull starts & one when it finishes, naming the image, & none for its parts or
  updates

#### Scenario: Pull fails

- **WHEN** a plugin image can't be pulled in a plain run
- **THEN** its finishing record has the level error & says why

#### Scenario: Lookup task

- **GIVEN** a repo with dependencies to look up
- **WHEN** `doup update` is run with plain progress
- **THEN** there is no record for its lookup task's start, updates or end

#### Scenario: Tool output

- **GIVEN** an update whose plugin runs a tool that writes 50 lines
- **WHEN** `doup update` is run with plain progress at the default log level
- **THEN** there is one `tool finished` record for it, & no record for its start, its steps or any of its lines

## ADDED Requirements

### Requirement: A small run shows each action being carried out

For a run of at most 5 repos, the region SHALL show, below the row of a repo in execute, a row per action being carried
out, naming it, with its step & how long it has been carried out. While a tool runs for it or its plugin logs, a row
below that SHALL show the tool's command, if any, & the action's latest output line. Actions waiting their turn SHALL
get no row.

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
