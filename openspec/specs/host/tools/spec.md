# host/tools Specification

## Purpose

Defines how the doup host runs tool containers for ecosystem plugins through `host.run`: when a plugin may run one, what
the tool container is given & how its outcome is reported.

## Requirements

### Requirement: Tools only run during an update

The host SHALL run a tool only while an `applyUpdates` call to the same container is in flight. Any other `host.run`
SHALL fail with "not permitted", & nothing SHALL be run.

#### Scenario: During discovery

- **WHEN** a plugin calls `host.run` while handling `discoverDeps`
- **THEN** it fails with "not permitted"

#### Scenario: After the update

- **GIVEN** a container whose `applyUpdates` call has returned
- **WHEN** the plugin calls `host.run`
- **THEN** it fails with "not permitted"

### Requirement: Tool requests are checked

A request with an empty image, an empty command, a relative working dir or an env var name that is empty or holds `=`
SHALL fail with "invalid request", saying what is wrong, & nothing SHALL be run.

#### Scenario: Empty command

- **WHEN** a plugin handling `applyUpdates` calls `host.run` with an empty command
- **THEN** it fails with "invalid request" saying the command is empty

### Requirement: A tool runs in its plugin's sandbox

A tool SHALL run in its plugin's sandbox, with its plugin's network. When the plugin has a proxy session, the tool SHALL
share it, & SHALL be given the same proxy env vars & CA as the plugin, over any env vars the request sets.

#### Scenario: Placeholder in a tool

- **GIVEN** a plugin whose config holds the placeholder of `npm_token`, whose hosts include `registry.npmjs.org`
- **WHEN** it runs a tool that sends the placeholder to `https://registry.npmjs.org/`
- **THEN** the request reaches the registry with the real secret

#### Scenario: Proxy env can't be overridden

- **WHEN** a plugin runs a tool with the env var `HTTPS_PROXY=http://elsewhere:8080`
- **THEN** the tool's `HTTPS_PROXY` is the proxy's address

#### Scenario: Offline plugin's tool

- **GIVEN** a plugin with `network: false`
- **WHEN** it runs a tool that connects to any address
- **THEN** the connection fails

### Requirement: A tool gets the workspace, scratch & cache dirs

A tool SHALL get its plugin container's workspace at `/workspace`, writable. It SHALL also get `/container-init`, the
plugin container's scratch dir, read-only. It SHALL also get `/container-cache`, a writable dir shared by every tool of
the plugin until the plugin is closed, which the plugin itself can't see. The scratch & cache dirs SHALL be usable
whichever user the plugin & its tools run as.

#### Scenario: Workspace owned by another user

- **GIVEN** a worktree owned by a uid other than the one doup runs as
- **WHEN** the plugin writes to its `/container-init` & a tool writes to `/container-cache`
- **THEN** both writes succeed

#### Scenario: Script from the scratch dir

- **GIVEN** a plugin that wrote `run.sh` to its `/container-init`
- **WHEN** it runs a tool with the command `["sh", "/container-init/run.sh"]`
- **THEN** the tool runs the script, & can't write to `/container-init`

#### Scenario: Cache shared between tools

- **GIVEN** a tool that wrote a file to `/container-cache`
- **WHEN** a later tool of the same plugin, from another container, lists `/container-cache`
- **THEN** it sees the file

#### Scenario: Cache hidden from the plugin

- **WHEN** a plugin lists `/container-cache`
- **THEN** it doesn't exist

### Requirement: A tool runs as the workspace owner, with no capabilities

A tool SHALL run as the workspace dir's owner, in `/workspace` unless the request says otherwise, with no Linux
capabilities.

#### Scenario: Files keep their owner

- **GIVEN** a worktree owned by uid 1000
- **WHEN** a tool writes a file in `/workspace`
- **THEN** the file is owned by uid 1000

### Requirement: A tool's outcome is reported

A tool that exits with code 0 SHALL return its standard output & error. A tool that exits non-zero SHALL fail with
"exited", holding its exit code, its standard output & the last 4 KiB of its standard error. A tool that can't be run,
eg: its image can't be pulled, SHALL fail with "failed", saying why.

#### Scenario: Success

- **WHEN** a tool prints `ok` & exits with code 0
- **THEN** `host.run` returns `ok` as its standard output

#### Scenario: Image can't be pulled

- **WHEN** a plugin runs a tool with an image that doesn't exist
- **THEN** `host.run` fails with "failed", naming the image

### Requirement: A tool's run is bounded

A tool SHALL be killed & removed when it runs, its pull included, for longer than 30 minutes, or when the `applyUpdates`
call it was run for ends. The `host.run` call SHALL then fail with "failed". Every tool of an update SHALL be gone
before that update's `applyUpdates` call returns to its caller.

#### Scenario: Update ends first

- **GIVEN** a tool still running
- **WHEN** the plugin answers the `applyUpdates` call it was run for
- **THEN** the tool is killed & removed before `applyUpdates` returns to its caller

### Requirement: A tool's run is reported to its container's starter

The host SHALL be able to report a container's tool runs to whoever started the container: each tool starting, with its
image & command, each line it writes to standard output or error as it is written, & its end, with its exit code or why
it couldn't be run or was killed. Each `host.log` message from the container SHALL be reported too. Everything reported
SHALL have every secret value the host holds for the plugin masked. A tool's output SHALL still be returned to its
plugin unchanged.

#### Scenario: Lines as they are written

- **GIVEN** a container started with a listener for its tools
- **WHEN** its plugin runs a tool that writes a line, sleeps 2 seconds, then writes another & exits with code 0
- **THEN** the listener gets the tool's start, the first line about 2 seconds before the second, then its end with code
  0, & the plugin gets both lines as the tool's output

#### Scenario: Secret in output

- **GIVEN** a direct plugin configured with a real secret, & a container of it started with a listener
- **WHEN** a tool it runs prints the secret
- **THEN** the listener gets the line with the secret masked, & the plugin gets the line unchanged

#### Scenario: Plugin message

- **GIVEN** a container started with a listener for its tools
- **WHEN** its plugin sends `host.log` with the message `rewriting imports`
- **THEN** the listener gets `rewriting imports`

#### Scenario: Tool killed

- **GIVEN** a container started with a listener, running a tool
- **WHEN** the update it was run for ends
- **THEN** the listener gets the tool's end, saying it was killed as its update ended

### Requirement: A tool's reported start names its working dir

When the host reports a tool starting to its container's starter, it SHALL include the dir the tool runs in, inside its
container: the working dir the request gives, or `/workspace` when it gives none. The dir SHALL be masked like
everything else reported.

#### Scenario: Working dir

- **GIVEN** a container started with a listener for its tools
- **WHEN** its plugin runs a tool with the working dir `/workspace/lib`, & then one without a working dir
- **THEN** the listener gets the first tool's start with the dir `/workspace/lib`, & the second's with `/workspace`

#### Scenario: Secret in working dir

- **GIVEN** a direct plugin configured with a real secret, & a container of it started with a listener
- **WHEN** it runs a tool whose working dir holds the secret
- **THEN** the listener gets the tool's start with the secret masked in its dir, & the tool runs in the dir as given
