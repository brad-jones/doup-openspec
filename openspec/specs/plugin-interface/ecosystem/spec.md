# plugin-interface/ecosystem Specification

## Purpose

Defines the ecosystem plugin interface: how a plugin that knows a package ecosystem (eg: cargo or npm) discovers a
workspace's dependencies, looks up their new versions & release notes, applies updates & runs tools to do so.

## Requirements

### Requirement: Discover dependencies

`discoverDeps` SHALL return every dependency of the workspace mounted at `/workspace`. A dependency SHALL have a name, a
registry (null for the ecosystem's default), its occurrences & a canonical current version. It SHALL be identified by
its name & registry together, so the same name from two registries is two dependencies.

#### Scenario: One dependency in two manifests

- **GIVEN** a workspace whose manifests `a/Cargo.toml` & `b/Cargo.toml` both depend on `serde`
- **WHEN** `discoverDeps` is called
- **THEN** it returns one `serde` dependency with two occurrences

#### Scenario: Same name, two registries

- **GIVEN** a workspace depending on `serde` from the default registry & from an alternate one
- **WHEN** `discoverDeps` is called
- **THEN** it returns two dependencies named `serde`, one with a null registry & one with the alternate registry

#### Scenario: Malformed manifest

- **GIVEN** a workspace with a manifest the plugin can't parse
- **WHEN** `discoverDeps` is called
- **THEN** it fails with an "invalid workspace" error naming the manifest

### Requirement: Occurrences locate a dependency

Each occurrence SHALL have the manifest's path, the lock file's path (null without one), the version as declared & the
version as locked (null without a lock file). Paths SHALL be relative to the workspace root. Versions SHALL be opaque to
the host.

#### Scenario: Locked occurrence

- **GIVEN** `apps/web/package.json` declaring `^1.2.3` & `apps/web/package-lock.json` locking `1.2.5`
- **WHEN** `discoverDeps` is called
- **THEN** the occurrence has manifest path `apps/web/package.json`, lock path `apps/web/package-lock.json`, declared
  version `^1.2.3` & locked version `1.2.5`

### Requirement: The current version is a plain version

A dependency's current version SHALL be a plain version, without constraints: usually the lowest locked version of its
occurrences, else the lowest declared version. The host SHALL only use it to identify & display the dependency.

#### Scenario: Lowest locked version

- **GIVEN** occurrences locked at `1.2.5` & `1.2.4`
- **WHEN** `discoverDeps` is called
- **THEN** the dependency's current version is `1.2.4`

### Requirement: Look up versions

`lookupVersions` SHALL take a dependency & return its next version, & its latest version when that differs. The next
version SHALL satisfy the constraints the manifests declare, & the latest version SHALL ignore them. It SHALL return
null when the dependency is already up to date.

#### Scenario: Next & latest

- **GIVEN** a dependency declared as `^1.2.3`, with `1.4.0` & `2.0.0` published
- **WHEN** `lookupVersions` is called
- **THEN** it returns next `1.4.0` & latest `2.0.0`

#### Scenario: Latest is next

- **GIVEN** a dependency declared as `^1.2.3`, with `1.4.0` the newest version published
- **WHEN** `lookupVersions` is called
- **THEN** it returns next `1.4.0` & no latest

#### Scenario: Up to date

- **GIVEN** a dependency already at its newest version
- **WHEN** `lookupVersions` is called
- **THEN** it returns null

### Requirement: Fetch release notes

`fetchReleaseNotes` SHALL take a dependency & a target version, & return a note for each version after the current one
up to the target. Each note SHALL have a version unique within the dependency, a URL a person can read it at & its body.

#### Scenario: Notes up to the target

- **GIVEN** a dependency at `1.2.3`, with `1.3.0` & `1.4.0` published
- **WHEN** `fetchReleaseNotes` is called with target `1.4.0`
- **THEN** it returns notes for `1.3.0` & `1.4.0`, each with its URL & only its own body

### Requirement: Apply updates

`applyUpdates` SHALL take a dependency & a target version, & update every occurrence in the workspace to the target, by
editing its manifests & lock files in place. It SHALL return null. The host SHALL commit whatever changed.

#### Scenario: Update in place

- **GIVEN** a writable workspace with `serde` at `1.2.3` in two manifests
- **WHEN** `applyUpdates` is called with target `1.4.0`
- **THEN** both manifests & their lock files declare & lock `1.4.0`, & the call returns null

### Requirement: Ecosystem plugins can run tools

The ecosystem interface SHALL import `host.run`, which runs a tool container to completion. It SHALL take an image, an
optional entrypoint, a command as an argument list with no implicit shell, env vars & an optional working dir. It SHALL
return the tool's standard output & error. Only `applyUpdates` may use it.

#### Scenario: Tool run

- **WHEN** a plugin handling `applyUpdates` calls `host.run` with image `rust:slim` & command `["cargo", "update"]`
- **THEN** it gets the command's standard output & error once it exits successfully

### Requirement: Tool run errors have kinds

`host.run` SHALL fail with one of: "not permitted", "invalid request", "failed" (the tool couldn't be run, eg: its image
can't be pulled) or "exited" (the tool exited non-zero). An "exited" error SHALL hold the exit code (null when unknown),
the standard output & the tail of the standard error.

#### Scenario: Tool exits non-zero

- **WHEN** a tool run through `host.run` exits with code 101
- **THEN** the call fails with an "exited" error holding code 101, the standard output & the tail of the standard error
