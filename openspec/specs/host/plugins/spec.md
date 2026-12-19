# host/plugins Specification

## Purpose

Defines how the doup host turns a plugin from a repo config into running plugin containers: which image it runs, what
each container is given, how it is configured & called, & how it is closed.

## Requirements

### Requirement: Plugins only run locked images

A plugin SHALL only run an image pinned by digest. A `use` pinned to a digest SHALL run as is. Any other image reference
SHALL run the digest its lock file entry records. A plugin with no entry in the lock file SHALL fail to load with a "not
locked" error that names the plugin & says to run `doup lock`, & nothing SHALL be started, unless the caller opted into
unlocked local images (see below).

#### Scenario: Locked range

- **GIVEN** `use: bun@^0.1` & a lock entry resolving `^0.1` to tag `0.1.3` & digest `sha256:01…`
- **WHEN** the plugin is loaded
- **THEN** its containers run `ghcr.io/brad-jones/doup-openspec/ecosystem-bun@sha256:01…`

#### Scenario: Pinned digest

- **WHEN** a plugin with `use: ghcr.io/acme/doup-npm@sha256:ab…` is loaded with no lock file
- **THEN** its containers run `ghcr.io/acme/doup-npm@sha256:ab…`

#### Scenario: Not locked

- **WHEN** a plugin with `use: ghcr.io/acme/doup-npm:1.2.3` is loaded & the lock file has no entry for it
- **THEN** loading fails with a "not locked" error naming the plugin & `doup lock`, & no sandbox or container is created

### Requirement: Unlocked local images on request

When the caller opts into unlocked local images, a plugin with an exact tag & no lock entry SHALL run the image the
runtime already has under that tag, pinned to that image's local identity, which SHALL be the plugin's image digest. It
SHALL never be pulled. A range, or a tag the runtime doesn't have, SHALL still fail as "not locked". A locked plugin
SHALL still run its locked digest.

#### Scenario: Locally built image

- **GIVEN** the opt-in, `use: ghcr.io/acme/doup-npm:dev` with no lock entry, & an image the runtime has as
  `ghcr.io/acme/doup-npm:dev`
- **WHEN** the plugin is loaded
- **THEN** its containers run that image by its local identity, & nothing is pulled

#### Scenario: Tag not present

- **GIVEN** the opt-in & `use: ghcr.io/acme/doup-npm:dev`, which the runtime doesn't have
- **WHEN** the plugin is loaded
- **THEN** loading fails with a "not locked" error naming the plugin, & nothing is pulled or created

#### Scenario: Range without a lock

- **GIVEN** the opt-in & `use: ghcr.io/acme/doup-npm@^1` with no lock entry
- **WHEN** the plugin is loaded
- **THEN** loading fails with a "not locked" error naming the plugin

#### Scenario: Locked plugin with the opt-in

- **GIVEN** the opt-in & a plugin with a lock entry
- **WHEN** it is loaded
- **THEN** its containers run the locked digest

### Requirement: Script plugins are not supported yet

A plugin whose `use` is a script SHALL fail to load with an "unsupported plugin" error naming the plugin.

#### Scenario: Script plugin

- **WHEN** a plugin with `use: ./.doup/ecosystems/apm.ts` is loaded
- **THEN** loading fails with an "unsupported plugin" error naming the plugin

### Requirement: Each plugin gets a sandbox of its own

Every container of a plugin, & every tool it runs, SHALL run in one sandbox that belongs to that plugin alone. A plugin
SHALL be able to start any number of containers.

#### Scenario: Two plugins

- **GIVEN** two loaded plugins, each with a started container
- **WHEN** the containers of one try to reach the containers of the other
- **THEN** they can't

### Requirement: An ecosystem container serves one workspace

An ecosystem plugin container SHALL be started on one workspace dir, mounted at `/workspace`, read-only or writable as
the caller asks. It SHALL run as the workspace dir's owner.

#### Scenario: Read-only workspace

- **GIVEN** an ecosystem container started read-only on a workspace
- **WHEN** the plugin writes to `/workspace`
- **THEN** the write fails & the workspace is unchanged

#### Scenario: Writable workspace

- **GIVEN** an ecosystem container started writable on a worktree owned by uid 1000
- **WHEN** the plugin writes a file in `/workspace`
- **THEN** the file is in the worktree, owned by uid 1000

### Requirement: Updates need a writable workspace

Calling `applyUpdates` on an ecosystem container started read-only SHALL fail without calling the plugin.

#### Scenario: Update on a read-only container

- **GIVEN** an ecosystem container started read-only
- **WHEN** `applyUpdates` is called on it
- **THEN** the call fails saying the workspace is read-only, & the plugin never receives it

### Requirement: A platform container has no workspace

A platform plugin container SHALL be started without any workspace.

#### Scenario: No workspace

- **GIVEN** a started platform container
- **WHEN** the plugin lists `/workspace`
- **THEN** it doesn't exist

### Requirement: Every container is given its config as env vars

Starting a container SHALL give it the plugin's config as env vars, as the plugin interface describes: the plugin's
`with`, with the shared `with` merged in & its secret references resolved. A container SHALL be started without anything
else of the config, & the plugin's `with` SHALL never be passed in its arguments.

#### Scenario: Config as env vars

- **GIVEN** a plugin with `with: { a: 1 }` & a shared `with: { b: two }`
- **WHEN** a container of it is started
- **THEN** it has the env vars `A=1` & `B=two`

#### Scenario: Config rejected

- **WHEN** a plugin writes `invalid repository` to its standard error & exits with code 1 because it can't use its
  config
- **THEN** its calls fail with a "crashed" error holding exit code 1 & `invalid repository`

### Requirement: Plugin errors are typed

An error a plugin method declares SHALL reach the caller as a plugin error carrying its kind, message & causes. An
"unsupported" error SHALL be recognisable as such.

#### Scenario: Not found

- **WHEN** a plugin's `lookupVersions` fails with a "not found" error & one cause
- **THEN** the caller gets a plugin error of kind "not found" with that message & cause

#### Scenario: Optional method unsupported

- **WHEN** a platform plugin's `inspectBranches` fails with "unsupported", or with "method not found"
- **THEN** the caller can tell the error means the method isn't implemented

#### Scenario: Wrong kind of plugin

- **WHEN** an image that only implements the platform interface is started as an ecosystem plugin & `discoverDeps` is
  called
- **THEN** the call fails with an error the caller can tell means the method isn't implemented

### Requirement: Plugin answers are untrusted

A result SHALL be checked against its method's declared result schema, & one that doesn't match, eg: a missing required
member, a null where none is allowed, a value outside an enum, or anything but null from a method whose result is null,
SHALL fail the call with an "invalid response" error. An error the method doesn't declare SHALL reach the caller as a
plugin error of kind "other", with its message. Nothing a plugin answers SHALL crash the host.

#### Scenario: Malformed result

- **WHEN** a plugin answers `discoverDeps` with a string
- **THEN** the call fails with an "invalid response" error naming the plugin & method

#### Scenario: Missing required member

- **WHEN** a plugin answers `lookupVersions` with a versions object that has no `next`
- **THEN** the call fails with an "invalid response" error naming the plugin & method

#### Scenario: Non-null result where null is declared

- **WHEN** a plugin answers `applyUpdates` with `true`
- **THEN** the call fails with an "invalid response" error

#### Scenario: Undeclared error

- **WHEN** a plugin answers a call with an internal error, eg: because its handler panicked
- **THEN** the caller gets a plugin error of kind "other" with the plugin's message

### Requirement: A crashed plugin fails its calls

When a plugin container exits, every call to it in flight & every later call SHALL fail with the same "crashed" error,
holding the plugin's name, its exit code & the last 4 KiB of its standard error, including a last line without a
newline. The error SHALL only be settled once all of the container's output has been delivered.

#### Scenario: Plugin exits mid-call

- **GIVEN** a call to a plugin in flight
- **WHEN** the plugin writes `boom` to its standard error & exits with code 2
- **THEN** the call fails with a "crashed" error holding exit code 2 & `boom`

#### Scenario: Last words without a newline

- **GIVEN** two calls to a plugin in flight
- **WHEN** the plugin writes `fatal` to its standard error, without a newline, & exits at once
- **THEN** both calls, & a later one, fail with the same "crashed" error holding `fatal`

### Requirement: Calls to a container may run concurrently

A container SHALL accept calls concurrently, each answered independently & in any order, except `applyUpdates`: a second
`applyUpdates` while one is in flight on the same container SHALL fail without calling the plugin.

#### Scenario: Concurrent calls

- **GIVEN** a started ecosystem container
- **WHEN** `lookupVersions` is called for two dependencies at once, & the first takes longer
- **THEN** the second call returns first, & both get their own result

#### Scenario: Overlapping updates

- **GIVEN** a writable ecosystem container with an `applyUpdates` call in flight
- **WHEN** `applyUpdates` is called on it again
- **THEN** the second call fails saying an update is already in progress, & the plugin never receives it

### Requirement: An abandoned update stops its container

When the caller of `applyUpdates` gives up before the plugin answers, eg: its context is cancelled or its deadline
passes, the container SHALL be stopped & removed, & its tools killed, before the call returns. The container SHALL then
be closed, so nothing keeps writing to the workspace.

#### Scenario: Cancelled update

- **GIVEN** a plugin whose `applyUpdates` keeps writing to the workspace until it is stopped
- **WHEN** the caller cancels the call
- **THEN** the call returns the cancellation only once the container is gone, & the workspace no longer changes

### Requirement: Closing releases everything

Closing a container SHALL stop & remove it. Closing a plugin SHALL close its containers, its proxy session & its
sandbox, & remove its scratch dirs. Closing the host SHALL close every plugin still open, then the proxy. Anything
closed SHALL fail later calls with a "closed" error.

#### Scenario: Close a plugin

- **GIVEN** a plugin with two started containers
- **WHEN** the plugin is closed
- **THEN** both containers & its sandbox are removed, & calling either container fails with a "closed" error

#### Scenario: Close the host

- **GIVEN** a host with open plugins & a running proxy
- **WHEN** the host is closed
- **THEN** every plugin is closed, then the proxy stops, & nothing the host started is left running

### Requirement: An ecosystem's notes plugins come from its image's labels

A notes plugin of an ecosystem SHALL be the image its ecosystem's image declares under `dev.doup.notes.<name>`, & SHALL
run exactly that image. Asking for a name the image doesn't declare SHALL fail with an "unknown notes plugin" error
naming the ecosystem & the name. A value that isn't an image pinned by digest, nor a local image ID, SHALL fail with an
"invalid notes plugin" error naming the ecosystem & the label, & nothing SHALL be started.

#### Scenario: Declared by digest

- **GIVEN** an ecosystem `go` whose image is labelled `dev.doup.notes.github=ghcr.io/acme/notes-github@sha256:<64 hex>`
- **WHEN** its notes plugin `github` is asked for
- **THEN** its containers run `ghcr.io/acme/notes-github@sha256:<64 hex>`

#### Scenario: Declared by local image ID

- **GIVEN** an ecosystem whose image is labelled `dev.doup.notes.github=sha256:<64 hex>`, an image the runtime has
- **WHEN** its notes plugin `github` is asked for, without the unlocked local images opt-in
- **THEN** its containers run that exact image, & nothing is pulled

#### Scenario: Not declared

- **GIVEN** an ecosystem `go` whose image declares no `gitlab` notes plugin
- **WHEN** its notes plugin `gitlab` is asked for
- **THEN** it fails with an "unknown notes plugin" error naming `go` & `gitlab`

#### Scenario: Not pinned

- **GIVEN** an ecosystem `go` whose image is labelled `dev.doup.notes.github=ghcr.io/acme/notes-github:1.2.3`
- **WHEN** its notes plugin `github` is asked for
- **THEN** it fails with an "invalid notes plugin" error naming `go` & `dev.doup.notes.github`, & nothing is started

### Requirement: A notes plugin is loaded once, when first needed

An ecosystem's notes plugin SHALL be loaded & its container started the first time it is asked for, & later requests
SHALL share that container, or the error that loading or starting it failed with. Loading SHALL NOT stop when the caller
that started it gives up, so the others still get its result. An ecosystem whose notes plugins are never asked for SHALL
start none. Closing the ecosystem SHALL close its notes plugins.

#### Scenario: Shared container

- **WHEN** an ecosystem's notes plugin `github` is asked for twice, concurrently
- **THEN** one container of it is started, & both get it

#### Scenario: Closed with its ecosystem

- **GIVEN** an ecosystem whose notes plugin `github` has a started container
- **WHEN** the ecosystem is closed
- **THEN** the notes container & its sandbox are removed, & asking for `github` again fails with a "closed" error

#### Scenario: Failed load is kept

- **GIVEN** an ecosystem whose notes plugin `github` failed to load because its image couldn't be pulled
- **WHEN** `github` is asked for again
- **THEN** it fails with the same error, without pulling again

#### Scenario: First caller gives up

- **GIVEN** two concurrent requests for the notes plugin `github`, while its image is being pulled
- **WHEN** the first caller's context is cancelled
- **THEN** the first gets its cancellation, & the second still gets the started container

#### Scenario: Never needed

- **GIVEN** an ecosystem whose image declares a notes plugin
- **WHEN** a run never asks for it
- **THEN** no container or sandbox of the notes plugin is created

### Requirement: A notes plugin runs with its ecosystem's config

A notes plugin SHALL be given its ecosystem's config, its `with` with the shared `with` merged in & its secret
references resolved, & its ecosystem's network access, but SHALL run in a sandbox & proxy session of its own. Its name,
in logs & errors, SHALL be `<ecosystem>/<name>`.

#### Scenario: Same config

- **GIVEN** an ecosystem `go` with `with: { github_token: "${secret:github_token}" }` & a notes plugin `github`
- **WHEN** the notes plugin's container is started
- **THEN** it has the env var `GITHUB_TOKEN` resolved as the ecosystem's is, & its name is `go/github`

#### Scenario: Same network

- **GIVEN** an ecosystem with `network: { allow: [api.github.com] }`
- **WHEN** its notes plugin tries to reach `example.com`
- **THEN** it is refused, as the ecosystem would be

### Requirement: A notes container has no workspace

A notes plugin's container SHALL be started without any workspace.

#### Scenario: No workspace

- **GIVEN** a started notes container
- **WHEN** the plugin lists `/workspace`
- **THEN** it doesn't exist
