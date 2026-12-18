# Spec Delta

## MODIFIED Requirements

### Requirement: Telemetry never holds a secret or a plugin's config

The host SHALL never put a plugin's config into a log record or a span, nor a tool's output into a span. Every secret
value the host holds for a plugin SHALL be masked in that plugin's log records, standard error lines, tools' output
lines & error messages & causes, before they are logged, recorded on a span or returned to the caller.

#### Scenario: Direct plugin's config

- **GIVEN** `proxy.disabled: true` & a plugin configured with a real secret
- **WHEN** its container is started & called, with debug logging & tracing on
- **THEN** no log record or span holds the secret's value

#### Scenario: Secret echoed by a plugin

- **GIVEN** `proxy.disabled: true` & a plugin configured with a real secret
- **WHEN** the plugin logs the secret, writes it to its standard error & fails a call with it in the message & a cause
- **THEN** the log records, the span & the error the caller gets all show it masked

#### Scenario: Secret echoed by a tool

- **GIVEN** `proxy.disabled: true` & a plugin configured with a real secret
- **WHEN** a tool it runs prints the secret, with debug logging & tracing on
- **THEN** the tool's output line is logged with the secret masked, & no span holds the line

## ADDED Requirements

### Requirement: Tool output is logged at debug

Every line a tool writes to its standard output or error SHALL be logged at debug level, as it is written, tagged with
the plugin's name, the tool's image & command, the stream & any attributes the container's starter gave it, eg: the repo
& action it applies an update for. A tool's start & end SHALL be logged at debug too, the end with its exit code.

#### Scenario: Tool line

- **GIVEN** a container started with the attributes `repo` & `action`
- **WHEN** its plugin runs `go mod tidy`, which writes `go: downloading golang.org/x/mod v0.31.0` to its standard error
- **THEN** the host logs a debug record holding the line, tagged with the plugin, the image, `go mod tidy`, the standard
  error stream, & the `repo` & `action`
