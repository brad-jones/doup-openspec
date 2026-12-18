## MODIFIED Requirements

### Requirement: Quiet levels silence progress

A command's progress, live or plain, SHALL be shown only when the log level is `warn` or more verbose, so `-q`, `-qq`,
or a `DOUP_LOG` of `error` or `off`, silence it too.

#### Scenario: DOUP_LOG silences progress

- **WHEN** `doup update` is run with `DOUP_LOG=error`
- **THEN** no progress is written

### Requirement: Logs are human or JSON

`--log-format human`, the default, SHALL write logs for people: a level, a message & its attributes per record, styled
only when standard error is a terminal, & starting with its time when standard error isn't a terminal or progress is
plain. `--log-format json` SHALL write one JSON object per record per line, with its time, level, message & attributes.
Any other format SHALL fail with a usage error.

#### Scenario: JSON logs in CI

- **WHEN** a command is run with `--log-format json -v`
- **THEN** every line on standard error that is a log record is a JSON object with its time, level, message & attributes

#### Scenario: Not a terminal

- **GIVEN** standard error is redirected to a file
- **WHEN** a command is run with human logs
- **THEN** the file holds no terminal escape codes, & every record starts with its time

#### Scenario: Terminal

- **GIVEN** standard error is a terminal & progress is live
- **WHEN** a command is run with human logs & `-v`
- **THEN** its records have no time

## ADDED Requirements

### Requirement: Progress isn't logged twice

A moment a run shows as progress that isn't a failure, eg: an update available, an action planned or an action done,
SHALL NOT also be logged at `info` or above, so `-v` shows it once. It MAY be logged at `debug` or below. A failure
keeps its warning or error record, so `-q`, which silences progress, still shows it as it happens.

#### Scenario: Verbose run

- **GIVEN** a repo with one update available
- **WHEN** `doup update -v` is run
- **THEN** standard error shows the update once, as progress

#### Scenario: Quiet failure

- **GIVEN** a repo whose pull request can't be opened
- **WHEN** `doup update -q` is run
- **THEN** standard error shows the failure as an error record
