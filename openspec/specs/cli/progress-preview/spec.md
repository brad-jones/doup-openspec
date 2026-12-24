# cli/progress-preview Specification

## Purpose

Defines a development command that plays a scripted, fully mocked update through doup's real progress rendering, so the
rendering can be worked on & looked at without Docker, the network, GitHub or a real run. It is a tool for developing
doup & is not part of its normal builds.

## Requirements

### Requirement: A mocked scenario is played through the real renderer

`doup preview-progress` SHALL play a named scenario: a scripted sequence of the same events a real run reports, with
timing like a real run's, through the same progress rendering `doup update` uses, writing to standard error as `doup
update` does. Besides exporting telemetry when configured, it SHALL NOT start a container runtime, use the network, read
a config, need a credential or change any file. It SHALL then write a mocked report to standard output as `doup update`
does.

#### Scenario: Play the default scenario

- **WHEN** `doup preview-progress` is run on a machine with no Docker daemon & no network
- **THEN** the default scenario plays to its end, drawn as `doup update` would draw it, & the command succeeds

#### Scenario: No side effects

- **GIVEN** telemetry is not configured
- **WHEN** any scenario is played
- **THEN** no container, network connection, credential lookup or file change happens

### Requirement: Scenarios cover the cases a renderer must handle

The scenarios SHALL include at least: one repo with a typical update; many repos at once with their events interleaved;
images pulled with several parts, some shared by several repos; a long lookup of many dependencies; a failed pull; a
failed repo; a run with nothing to do; & a task with an unknown total. `--list` SHALL list them with a line each. An
unknown scenario SHALL fail naming the ones there are.

#### Scenario: List

- **WHEN** `doup preview-progress --list` is run
- **THEN** every scenario's name is listed with a one line description

#### Scenario: Unknown scenario

- **WHEN** `doup preview-progress nope` is run
- **THEN** it fails, naming the scenarios there are

### Requirement: Playback is adjustable

The speed of a scenario SHALL be adjustable, down to instant, & a scenario SHALL play the same events in the same order
every time it is played, so renderings can be compared. The global flags & the terminal detection that affect rendering,
eg: `-q`, `--progress` & `--log-format`, SHALL apply as they do to `doup update`.

#### Scenario: Instant

- **WHEN** a scenario is played at instant speed
- **THEN** its events are rendered without waiting, in the same order as at normal speed

#### Scenario: Quiet

- **WHEN** a scenario is played with `-q`
- **THEN** no progress is written, as with `doup update -q`

#### Scenario: Plain in a terminal

- **WHEN** a scenario is played in a terminal with `--progress plain`
- **THEN** its events are written as timestamped records, as `doup update --progress plain` writes them

### Requirement: The command is only in development builds

A `doup` built for release SHALL NOT have the `preview-progress` command. A development command SHALL build & run it,
passing on what follows `--` as its arguments.

#### Scenario: Release build

- **WHEN** a release `doup` is asked for `preview-progress`
- **THEN** it reports an unknown command

#### Scenario: Development command

- **WHEN** the development command is run with `-- many-repos`
- **THEN** the `many-repos` scenario is played

### Requirement: Scenarios cover a large run & an interrupted run

Besides the cases every renderer must handle, the scenarios SHALL include a run of enough repos for a large run's single
summary line, & a run interrupted part way, shown stopping as `doup update` shows it.

#### Scenario: Large run

- **WHEN** `doup preview-progress many-repos` is played in a terminal
- **THEN** the region is a single summary line

#### Scenario: Interrupted

- **WHEN** `doup preview-progress interrupted` is played in a terminal
- **THEN** the region says the run is stopping part way, until the scenario's run ends

### Requirement: Scenarios cover the execute stage

The scenarios SHALL include a run whose execute stage carries out more updates than `concurrency.apply_updates` allows
at once, so some wait their turn. Its plugin SHALL run tools writing many output lines, & log messages, & one tool SHALL
exit non-zero, failing its update.

#### Scenario: Execute

- **WHEN** `doup preview-progress execute` is played in a terminal
- **THEN** the region shows a row per update being carried out with its step, a row below it with its tool & latest
  output line while it applies, & the repo's count of queued actions, & the failed update gets a permanent line with the
  tool's error

#### Scenario: Execute plain

- **WHEN** `doup preview-progress execute --progress plain` is played
- **THEN** each update gets an `action started` record, the failing tool a `tool finished` record at warn naming its
  dir, & no tool that exits with code 0 a `tool finished` record
