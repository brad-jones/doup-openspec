# plugin-sdk/typescript Specification

## Purpose

Defines what doup's TypeScript plugin SDK gives the author of a TypeScript script plugin: serving a plugin role over
standard input & output by implementing its methods, calling & logging through the host, & failing with the plugin
interface's declared errors, without handling any JSON-RPC detail.

## Requirements

### Requirement: Serving a role

The SDK SHALL offer a way to serve each plugin role (ecosystem, platform & notes) on the process's standard input &
output, given an implementation of every method that role exports. Serving SHALL last until standard input closes, & the
process SHALL then exit with status `0`.

#### Scenario: Serve an ecosystem

- **GIVEN** a script that serves the ecosystem role with an implementation of each of its methods
- **WHEN** the host calls `discoverDeps`
- **THEN** the host gets that implementation's answer

#### Scenario: Host closes

- **GIVEN** a script serving a role
- **WHEN** the host closes the script's standard input
- **THEN** the script exits with status `0`

### Requirement: Every method must be implemented

Serving a role SHALL refuse to start when the implementation lacks a method the role exports, naming that method, & the
process SHALL exit with a non-zero status before reading any message. A method the role's document calls optional
(`resolveSources` & `inspectBranches`) MAY be left out, & SHALL then fail with the "unsupported" error kind.

#### Scenario: Missing method

- **WHEN** a script serves the ecosystem role without `applyUpdates`
- **THEN** it exits with a non-zero status, its standard error naming `applyUpdates`

#### Scenario: Optional method left out

- **GIVEN** an ecosystem script that implements every method but `resolveSources`
- **WHEN** the host calls `resolveSources`
- **THEN** the host gets a plugin error of kind "unsupported"

### Requirement: Handlers get typed params & the host

Each method's implementation SHALL be given its params as the interface's types, already checked (see `bindings/types`),
& a context holding the host's methods for that role & a signal that fires when the connection ends. Calls made through
that context SHALL carry the trace context of the call being handled.

#### Scenario: Calling the host while handling

- **GIVEN** an ecosystem script whose `discoverDeps` calls `host.run`
- **WHEN** the host calls `discoverDeps` with trace context
- **THEN** the host receives `host.run` carrying that trace context, & `discoverDeps` gets its result

#### Scenario: Connection ends mid-call

- **GIVEN** a call in flight in a script
- **WHEN** the host closes the connection
- **THEN** the call's signal fires

### Requirement: Console output is logged through the host

While a role is served, every message the script writes through the console SHALL be sent to the host as `host.log`,
`console.debug` at `debug`, `console.log` & `console.info` at `info`, `console.warn` at `warn` & `console.error` at
`error`, carrying the trace context of the call it was written while handling, if any.

#### Scenario: console.log in a handler

- **GIVEN** an ecosystem script whose `discoverDeps` calls `console.log("found", 2)`
- **WHEN** the host calls `discoverDeps` with trace context
- **THEN** the host receives `host.log` at `info` with the message `found 2` & that trace context, & the protocol stream
  holds nothing else

### Requirement: Standard output is kept for the protocol

From the SDK's import until serving starts, console output & writes to `process.stdout` SHALL go to standard error, so
nothing a script writes reaches standard output but protocol messages.

#### Scenario: Output before serving

- **GIVEN** a script that calls `console.log("starting")` & `process.stdout.write("x")` at its top level, then serves a
  role
- **WHEN** the host calls one of its methods
- **THEN** `starting` & `x` are in the container's standard error, & the call succeeds

### Requirement: A logger with attributes

The SDK SHALL offer a logger with `debug`, `info`, `warn` & `error` methods, each taking a message & optional structured
attributes, that sends `host.log` with that level, message & attributes, carrying the current call's trace context.

#### Scenario: Attributes

- **WHEN** a script logs `warn` with the message `skipped` & the attributes `{ manifest: "apm.yml" }`
- **THEN** the host receives `host.log` at `warn` with the message `skipped` & the attribute `manifest: apm.yml`

### Requirement: Declared plugin errors

The SDK SHALL let an implementation fail with any of the plugin interface's error kinds, a message & a list of causes,
which SHALL reach the host as that kind's declared error with `data.causes`. Any other thrown error SHALL reach the host
as an undeclared error whose message is the thrown error's message.

#### Scenario: Not found

- **WHEN** a script's `lookupVersions` fails with the "not found" kind, the message `no such package` & one cause
- **THEN** the host gets a plugin error of kind "not found" with that message & cause

#### Scenario: Thrown error

- **WHEN** a script's `discoverDeps` throws `new Error("boom")`
- **THEN** the host gets a plugin error of kind "other" with the message `boom`

### Requirement: Results are checked before they are sent

An implementation's result SHALL be checked against its method's result type before it is sent. A result that doesn't
match SHALL be sent as an undeclared error saying why, never as a result.

#### Scenario: Wrong result

- **WHEN** a script's `discoverDeps` returns a string
- **THEN** the host gets a plugin error of kind "other" saying the result isn't a list of dependencies
