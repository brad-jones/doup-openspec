## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Scenarios cover a large run & an interrupted run

Besides the cases every renderer must handle, the scenarios SHALL include a run of enough repos for a large run's single
summary line, & a run interrupted part way, shown stopping as `doup update` shows it.

#### Scenario: Large run

- **WHEN** `doup preview-progress many-repos` is played in a terminal
- **THEN** the region is a single summary line

#### Scenario: Interrupted

- **WHEN** `doup preview-progress interrupted` is played in a terminal
- **THEN** the region says the run is stopping part way, until the scenario's run ends
