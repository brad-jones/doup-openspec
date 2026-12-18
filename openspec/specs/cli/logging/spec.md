# cli/logging Specification

## Purpose

Defines how every doup command logs & traces: which stream gets what, how verbose it is, the log formats, masking of
secret values, & exporting telemetry only when the user configures it.

## Requirements

### Requirement: Logs go to standard error

Every doup command SHALL write its logs, & any other diagnostics, to standard error. Standard output SHALL hold only the
command's own output (eg: `doup update`'s report), so it can be piped or captured on its own.

#### Scenario: Piping the report

- **WHEN** `doup update -vv > report.txt` is run
- **THEN** `report.txt` holds only the report, & every log record is on standard error

### Requirement: Verbosity flags pick the log level

Every doup command SHALL log at `warn` & above by default. `-v` SHALL lower that to `info`, `-vv` to `debug` & `-vvv` to
`trace`, a level below `debug`. `-q` SHALL raise it to `error`, & `-qq` SHALL turn logging off. Giving both `-v` & `-q`
SHALL fail with a usage error, unless `DOUP_LOG` is set.

#### Scenario: Default

- **WHEN** a command is run without verbosity flags
- **THEN** warnings & errors are logged, & info & debug records are not

#### Scenario: Trace

- **WHEN** a command is run with `-vvv`
- **THEN** trace, debug & info records are logged too

#### Scenario: Very quiet

- **WHEN** a command is run with `-qq`
- **THEN** nothing is logged, & the command's own output & exit status are unchanged

### Requirement: Quiet levels silence progress

A command's progress, live or plain, SHALL be shown only when the log level is `warn` or more verbose, so `-q`, `-qq`,
or a `DOUP_LOG` of `error` or `off`, silence it too.

#### Scenario: DOUP_LOG silences progress

- **WHEN** `doup update` is run with `DOUP_LOG=error`
- **THEN** no progress is written

### Requirement: DOUP_LOG overrides the flags

When `DOUP_LOG` is set, its value SHALL be the log level, whatever verbosity flags are given. It SHALL accept `trace`,
`debug`, `info`, `warn`, `error` & `off`, in any case. Any other value SHALL fail with a usage error naming the accepted
levels, before the command does anything.

#### Scenario: Override

- **WHEN** a command is run with `-q` & `DOUP_LOG=debug`
- **THEN** debug records are logged

#### Scenario: Conflicting flags

- **WHEN** a command is run with `-v -q` & `DOUP_LOG=info`
- **THEN** info records are logged, & there is no usage error

#### Scenario: Invalid level

- **WHEN** a command is run with `DOUP_LOG=loud`
- **THEN** it fails with a usage error listing `trace`, `debug`, `info`, `warn`, `error` & `off`, & runs nothing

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

### Requirement: Secret values are masked in logs

Every log record SHALL have each secret value & credential that doup knows of masked, in its message, its attributes &
any error it carries, before it is written or exported. doup SHALL know of every secret value & credential given in the
bot config, by file or env var.

#### Scenario: Token in an error

- **GIVEN** a bot config secret whose value is `ghp_secret`, & an error whose message holds it
- **WHEN** the error is logged
- **THEN** the record holds a mask in place of `ghp_secret`, whether logged or exported

### Requirement: Telemetry is off unless configured

doup SHALL export no traces & no logs, & make no telemetry network calls, unless OpenTelemetry's standard environment
variables configure an OTLP exporter: an OTLP endpoint, generic or for the signal, or `OTEL_TRACES_EXPORTER` or
`OTEL_LOGS_EXPORTER` set to `otlp`. `OTEL_SDK_DISABLED=true`, or a signal's exporter set to `none`, SHALL keep that
signal off. Any other value of a signal's exporter variable SHALL fail with a usage error naming `otlp` & `none`, before
the command does anything.

#### Scenario: Nothing set

- **GIVEN** no `OTEL_*` env vars
- **WHEN** a command is run
- **THEN** nothing is exported & no connection is made to any collector

#### Scenario: Endpoint set

- **GIVEN** `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318`
- **WHEN** a command is run
- **THEN** its traces & logs are exported to that collector

#### Scenario: Unsupported exporter

- **GIVEN** `OTEL_TRACES_EXPORTER=zipkin`
- **WHEN** a command is run
- **THEN** it fails with a usage error naming `otlp` & `none`, & runs nothing

### Requirement: OTLP over HTTP or gRPC

Exported telemetry SHALL be sent over OTLP using HTTP with protobuf by default, or gRPC when
`OTEL_EXPORTER_OTLP_PROTOCOL`, or the signal's own protocol variable, is `grpc`. Every other standard OTLP exporter
variable (eg: headers, timeout, certificates) SHALL be honoured. An unsupported protocol (eg: `http/json`) SHALL fail
with a usage error before the command does anything.

#### Scenario: gRPC collector

- **GIVEN** `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317` & `OTEL_EXPORTER_OTLP_PROTOCOL=grpc`
- **WHEN** a command is run
- **THEN** its traces & logs are exported over gRPC

#### Scenario: Unsupported protocol

- **GIVEN** an OTLP endpoint & `OTEL_EXPORTER_OTLP_PROTOCOL=http/json`
- **WHEN** a command is run
- **THEN** it fails with a usage error naming the supported protocols, & runs nothing

### Requirement: A command is one trace

Each run of a command SHALL be one trace, under a root span named for the command, with everything the command does
beneath it. Every log record made within a span SHALL carry that span's trace context, so exported logs & traces line
up.

#### Scenario: Update trace

- **GIVEN** an OTLP endpoint
- **WHEN** `doup update` is run
- **THEN** the collector receives one trace whose root span is the `update` command, with the run's repos & plugin calls
  beneath it

### Requirement: Telemetry never breaks or hangs a command

A failure to export telemetry SHALL never fail a command or change its exit status. Before exiting, doup SHALL flush any
telemetry it has not yet exported, whether the command succeeded, failed or was cancelled, & SHALL wait no more than a
bounded time for it.

#### Scenario: Collector down

- **GIVEN** an OTLP endpoint that refuses connections
- **WHEN** `doup update` succeeds
- **THEN** it exits with status `0`, after waiting no more than the bounded flush time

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

### Requirement: Exported logs follow the log level

When logs are exported, a record SHALL be exported only when it is at or above the log level, the same records as are
written to standard error. Verbose records, eg: a tool's output at debug, SHALL be exported only when that level was
asked for.

#### Scenario: Default level

- **GIVEN** an OTLP endpoint & no verbosity flags or `DOUP_LOG`
- **WHEN** `doup update` runs a tool that writes output
- **THEN** no record of the tool's output is exported

#### Scenario: Debug

- **GIVEN** an OTLP endpoint
- **WHEN** `doup update -vv` runs a tool that writes output
- **THEN** a debug record of each of its lines is exported
