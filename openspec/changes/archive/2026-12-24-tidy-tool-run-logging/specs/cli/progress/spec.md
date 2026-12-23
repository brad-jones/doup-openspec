# Spec Delta

## MODIFIED Requirements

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

- **WHEN** a tool run for an update in `/workspace/projects/app` exits with code 1 in a plain run
- **THEN** standard error has a `tool finished` record at warn, with the repo, action, image, command, `dir` of
  `/workspace/projects/app`, exit code & how long it took in milliseconds as attributes

#### Scenario: Tool couldn't be run

- **WHEN** a tool run for an update can't be run, or is killed, in a plain run
- **THEN** standard error has a `tool finished` record at warn, with its dir & why as attributes, & no exit code

#### Scenario: Action started

- **WHEN** an update starts being carried out in a plain run
- **THEN** standard error has an `action started` record at info, with the repo & action as attributes

### Requirement: Plain progress skips the noise

Plain progress SHALL write no record for a branch starting to be inspected, a task's updates, a task's child tasks, a
task done for one repo, eg: looking up its versions, an action's steps, a tool starting, a tool that exits with code 0
or an output line. A top level task of no one repo, eg: a pull, SHALL get a record when it starts & one when it
finishes, naming it & saying whether it succeeded or failed & why.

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

- **GIVEN** an update whose plugin runs a tool that writes 50 lines & exits with code 0
- **WHEN** `doup update` is run with plain progress at the default log level
- **THEN** there is no `tool finished` record for it, & no record for its start, its steps or any of its lines

#### Scenario: Successful tool when verbose

- **GIVEN** an update whose plugin runs a tool in `/workspace/projects/app` that exits with code 0
- **WHEN** `doup update -vv` is run with plain progress
- **THEN** standard error has one `tool finished` record for it, at debug, with its repo, action, image, command, `dir`
  of `/workspace/projects/app`, exit code & how long it took in milliseconds, & none at info

#### Scenario: Live progress unchanged

- **GIVEN** a run of 1 repo applying an update whose plugin runs tools that exit with code 0
- **WHEN** `doup update` is run in a terminal
- **THEN** the region shows each tool's command & latest line under its action as before, & the scrollback has no line
  for any tool
