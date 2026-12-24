## Purpose

Defines how the doup host runs a script plugin: which runtime image its containers run, what is written into them, how
its inline dependencies are installed, what identifies it, & which script languages it refuses.

## ADDED Requirements

### Requirement: TypeScript scripts run in a runtime container

A plugin whose `use` is a TypeScript or JavaScript script SHALL load like any other plugin of its role, & each container
of it SHALL run the script in the TypeScript runtime image (see `config/bot-config`). It SHALL get the sandbox, proxy
session, config env vars, workspace & error handling an image plugin of the same role gets (see `host/plugins`).

#### Scenario: Ecosystem script

- **GIVEN** an ecosystem with `use: ./.doup/ecosystems/apm.ts`, a script that serves the ecosystem interface
- **WHEN** it is loaded, a container of it is started on a workspace & `discoverDeps` is called
- **THEN** the call gets the script's answer, & the container ran the TypeScript runtime image

#### Scenario: Platform script

- **GIVEN** a platform with `use: ./.doup/platform.mjs`, a script that serves the platform interface
- **WHEN** it is loaded, a container of it is started & `listOpenPrs` is called
- **THEN** the call gets the script's answer, & the container has no `/workspace`

#### Scenario: Config & network as for an image

- **GIVEN** a script ecosystem with `with: { token: "${secret:token}" }` & `network: { allow: [api.example.com] }`
- **WHEN** its container is started & the script reads `TOKEN` & fetches `https://example.com`
- **THEN** `TOKEN` holds the secret's placeholder (see `proxy/secrets`), not its value, & the fetch is refused

### Requirement: A runtime image that can't be pulled fails the start

When the TypeScript runtime image isn't present & can't be pulled, starting a container of a script plugin SHALL fail as
starting an image plugin whose image can't be pulled does, with an error naming the plugin & the runtime image, &
nothing of the plugin SHALL run.

#### Scenario: Unknown runtime image

- **GIVEN** `script_runtimes: { typescript: "ghcr.io/acme/no-such-bun:1" }`, which doesn't exist
- **WHEN** a container of a script plugin is started
- **THEN** it fails with an error naming the plugin & `ghcr.io/acme/no-such-bun:1`

### Requirement: The script runs as loaded

A container of a script plugin SHALL run the script's content as it was when the plugin was loaded, written into the
container rather than mounted, so a later edit of the file changes nothing that is already loaded.

#### Scenario: Edited after loading

- **GIVEN** a loaded script plugin
- **WHEN** its file is edited & a new container of it is started
- **THEN** the container runs the script as it was when the plugin was loaded

### Requirement: The host supplies the SDK

Every TypeScript script's container SHALL be able to import the TypeScript plugin SDK (see `plugin-sdk/typescript`) as
`@doup/plugin`, at the version that matches the host, without downloading it & without the script declaring it.

#### Scenario: SDK import without network

- **GIVEN** a script that imports only `@doup/plugin`, of a plugin with `network: false`
- **WHEN** its container is started & called
- **THEN** the script runs & answers, & nothing was downloaded

### Requirement: Inline dependencies are installed as the script starts

A TypeScript script SHALL declare any other package it imports inline, with a version or range in the import specifier,
eg: `import { parse } from "yaml@2"`. Such packages SHALL be installed as its container starts, through the proxy &
within the plugin's network rules. A package that can't be installed SHALL make the container exit, & its calls fail as
"crashed".

#### Scenario: Versioned import

- **GIVEN** a script that imports `yaml@2`, with the default network rules
- **WHEN** its container is started & called
- **THEN** `yaml` 2.x is installed through the proxy & the script answers

#### Scenario: Install refused by the network rules

- **GIVEN** a script that imports `yaml@2`, of a plugin whose network rules don't allow the package registry
- **WHEN** its container is started & called
- **THEN** the call fails with a "crashed" error whose standard error says the package couldn't be installed

### Requirement: Standard output belongs to the protocol

A script's container SHALL use the script's standard input & output only for the plugin protocol. Whatever the runtime
or the package install writes besides SHALL go to standard error, & so to the host's logs, as for any plugin.

#### Scenario: Install progress

- **WHEN** a script's dependencies are installed as its container starts
- **THEN** the protocol stream holds only protocol messages, the install's output is in the container's standard error,
  & calls succeed

### Requirement: A script is identified by its content

A script plugin's digest, which identifies the script wherever an image plugin's digest is used (eg: pull request
fingerprints), SHALL be `sha256:` followed by the hex SHA-256 of the script's content. Editing the script SHALL change
it. Moving the script without changing it SHALL NOT.

#### Scenario: Edited script

- **GIVEN** a script plugin whose content hashes to `<a>`
- **WHEN** its content is changed so that it hashes to `<b>` & it is loaded again
- **THEN** its digest is `sha256:<b>`

### Requirement: Script ecosystems declare no notes plugins

An ecosystem that is a script SHALL declare no notes plugins: asking it for any notes plugin SHALL fail with an "unknown
notes plugin" error naming the ecosystem & the name, without reading any image's labels.

#### Scenario: Notes asked of a script

- **WHEN** the notes plugin `github` of a script ecosystem `apm` is asked for
- **THEN** it fails with an "unknown notes plugin" error naming `apm` & `github`, & nothing is started

### Requirement: Python scripts are not supported yet

A plugin whose `use` is a Python script SHALL fail to load with an "unsupported plugin" error naming the plugin & saying
Python script plugins are not supported yet, & nothing SHALL be started.

#### Scenario: Python script

- **WHEN** a plugin with `use: ./.doup/ecosystems/custom.py` is loaded
- **THEN** loading fails with an "unsupported plugin" error naming `custom` & saying Python script plugins are not
  supported yet
