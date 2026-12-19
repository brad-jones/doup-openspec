# plugin-interface/shared Specification

## Purpose

Defines what every doup plugin interface has in common: how each is described, how a plugin is configured, how it
reports errors & which host services every plugin can use.

## Requirements

### Requirement: Each plugin role is described by a document

Each plugin role, ecosystem, platform & notes, SHALL be described by an extended OpenRPC document that ships with doup.
Its exports SHALL be the methods a plugin of that role implements, & its imports the host methods such a plugin may
call. Every method SHALL pass its params by name.

#### Scenario: Discover

- **GIVEN** a plugin built on its role's generated bindings
- **WHEN** the host calls `rpc.discover`
- **THEN** the plugin answers with its role's document

#### Scenario: Params by name

- **WHEN** any method of any of the three documents is read
- **THEN** its params are passed by name

#### Scenario: Notes role

- **GIVEN** a notes plugin built on the notes role's generated bindings
- **WHEN** the host calls `rpc.discover`
- **THEN** the plugin answers with the notes document, which exports `fetchReleaseNotes` & imports `host.version` &
  `host.log`

### Requirement: A plugin speaks over its standard input & output

A plugin SHALL serve its interface on its standard input & output, writing nothing but messages to its standard output.
It SHALL write diagnostics to its standard error, & SHALL exit once its standard input closes.

#### Scenario: Served by the SDK

- **GIVEN** a plugin served by doup's SDK
- **WHEN** its standard input closes
- **THEN** it stops serving & exits successfully

### Requirement: A plugin is configured by env vars

A plugin SHALL be configured by the env vars its container starts with, one for each entry of its config. The var's name
SHALL be the entry's key upper-cased, eg: `github_token` as `GITHUB_TOKEN`. A string value SHALL be given as is, a
number as its decimal digits & a boolean as `true` or `false`. A plugin SHALL read its config at startup, & SHALL ignore
any var it doesn't know, as its config has the repo config's shared config merged in & the container has the usual env
vars too.

#### Scenario: Env var names & values

- **WHEN** a plugin's config is `{ repository: "acme/app", retries: 3, draft: true }`
- **THEN** its container has `REPOSITORY=acme/app`, `RETRIES=3` & `DRAFT=true`

#### Scenario: Unknown var

- **WHEN** a plugin starts with a var it doesn't know, alongside its own
- **THEN** it starts normally

### Requirement: A plugin rejects config it can't use

A plugin that can't use its config SHALL either write a message saying what is wrong to its standard error & exit with a
non-zero code, or answer calls with an "invalid config" error saying what is wrong.

#### Scenario: Invalid value

- **WHEN** a plugin starts with a value it can't use
- **THEN** it writes why to its standard error & exits non-zero, or fails its calls with an "invalid config" error

### Requirement: Plugin errors have kinds

Every error a plugin method declares SHALL be one of these kinds: invalid config, invalid input, invalid workspace, not
found, HTTP, invalid response, I/O, container, unsupported or other. Each kind SHALL have its own error code. Each error
SHALL carry its own message & the messages of its causes, outermost first.

#### Scenario: Error with causes

- **WHEN** a plugin fails to read `Cargo.toml` because the file doesn't exist
- **THEN** it answers with an I/O error whose message is about reading `Cargo.toml` & whose causes hold the underlying
  "no such file" message

#### Scenario: Optional method not implemented

- **WHEN** a plugin doesn't implement a method its document marks optional
- **THEN** calling the method fails with an "unsupported" error, or with "method not found", which the host treats the
  same way

### Requirement: Plugins can ask for the host's version

Every plugin interface SHALL import `host.version`, which returns the version of the doup host running the plugin.

#### Scenario: Host version

- **GIVEN** a host of version `1.2.3`
- **WHEN** a plugin calls `host.version`
- **THEN** it gets `1.2.3`

### Requirement: Plugins log through the host

Every plugin interface SHALL import `host.log`, a notification carrying a level (`debug`, `info`, `warn` or `error`), a
message & optional structured attributes.

#### Scenario: Log record

- **WHEN** a plugin sends `host.log` with level `warn`, a message & the attribute `manifest: Cargo.toml`
- **THEN** the host receives that level, message & attribute

### Requirement: The SDK connects a plugin's logger to the host

doup's plugin SDK SHALL connect the language's standard structured logger to `host.log`. A record logged while handling
a call SHALL carry that call's trace context.

#### Scenario: Logging while handling a call

- **GIVEN** a plugin using the SDK's logger
- **WHEN** it logs a record while handling a call that carried trace context
- **THEN** the host receives a `host.log` notification with the record's level, message & attributes, carrying that
  call's trace context
