# host/telemetry Specification

## Purpose

Defines how the doup host makes plugins observable: spans around plugin calls & tool runs, trace context carried into
plugins, & plugin & proxy logs reaching the host's own logs, without ever exposing a secret.

## Requirements

### Requirement: Each plugin call is traced

Every call the host makes to a plugin SHALL be in a span of its own, naming the plugin, its image & the method, &
recording the call's error when it fails. Starting a container & running a tool SHALL each have a span too.

#### Scenario: Failed call

- **WHEN** a call to `lookupVersions` fails with a "not found" error
- **THEN** its span names the plugin, its image & `lookupVersions`, & records the error

### Requirement: Calls carry their trace context into plugins

Every call the host makes to a plugin SHALL carry the W3C trace context of its span.

#### Scenario: Trace context received

- **WHEN** the host calls `discoverDeps` within a traced operation
- **THEN** the plugin receives a `traceparent` naming the call's span

### Requirement: Plugin logs reach the host's logs

Every `host.log` notification SHALL be logged by the host at its level, with its message & attributes, tagged with the
plugin's name. A level the interface doesn't define SHALL be logged at info. A notification that carries the trace
context of a call SHALL be logged within that call's span.

#### Scenario: Unknown level

- **WHEN** a plugin sends `host.log` with level `fatal`
- **THEN** the host logs it at info, tagged with the plugin's name

#### Scenario: Logs of concurrent calls

- **GIVEN** two calls to one plugin in flight
- **WHEN** the plugin logs while handling each, carrying each call's trace context
- **THEN** each record is logged within the span of the call it was sent for

#### Scenario: Log without trace context

- **WHEN** a plugin sends `host.log` without trace context
- **THEN** the host logs it tagged with the plugin's name, outside any call's span

### Requirement: Plugin standard error is kept

Every line a plugin container writes to its standard error SHALL be logged at debug level, tagged with the plugin's
name.

#### Scenario: Stderr line

- **WHEN** a plugin writes `warning: slow registry` to its standard error
- **THEN** the host logs it at debug level, tagged with the plugin's name

### Requirement: Proxy logs & request reports reach the host's logs

The proxy's own log records SHALL be logged tagged as the proxy's. Every request report SHALL be logged tagged with the
name of the plugin whose session made it: at warning level when it was denied or failed, otherwise at debug level.

#### Scenario: Denied request

- **WHEN** a plugin's request is denied by its network rules
- **THEN** the host logs a warning naming the plugin, the request's method & URL, & the reason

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

### Requirement: Tool output is logged at debug

Every line a tool writes to its standard output or error SHALL be logged at debug level, as it is written, tagged with
the plugin's name, the tool's image, command & working dir, the stream & any attributes the container's starter gave it,
eg: the repo & action it applies an update for. A tool's start & end SHALL be logged at debug too, with the same tags,
the end with its exit code.

#### Scenario: Tool line

- **GIVEN** a container started with the attributes `repo` & `action`
- **WHEN** its plugin runs `go mod tidy`, which writes `go: downloading golang.org/x/mod v0.31.0` to its standard error
- **THEN** the host logs a debug record holding the line, tagged with the plugin, the image, `go mod tidy`, the working
  dir, the standard error stream, & the `repo` & `action`

#### Scenario: Tool end names its dir

- **WHEN** a plugin runs a tool with the working dir `/workspace/lib`, which exits with code 0
- **THEN** the host logs a debug `tool finished` record with a `dir` of `/workspace/lib` & the exit code `0`

#### Scenario: Default dir

- **WHEN** a plugin runs a tool without a working dir
- **THEN** its debug `tool started` & `tool finished` records have a `dir` of `/workspace`
