# ecosystem-doup/discovery Specification

## Purpose

Defines what the doup ecosystem plugin treats as a dependency: the image plugins named by a repo's doup config, & where
each occurs.

## ADDED Requirements

### Requirement: The repo config is read from the workspace root

The plugin SHALL read the repo config at the root of the workspace, the first of `doup.json`, `doup.yaml` & `doup.yml`
that exists, as written: env overrides SHALL NOT apply & references like `${secret:...}` SHALL stay unresolved. It SHALL
NOT search sub directories or parents. A workspace with no repo config SHALL have no dependencies. A config that can't
be read, or isn't valid, SHALL fail with `InvalidWorkspace` naming the file & the reasons. The plugin SHALL ignore every
setting it is given.

#### Scenario: A YAML config

- **GIVEN** a workspace whose root has a valid `doup.yaml`
- **WHEN** dependencies are discovered
- **THEN** the plugins of that file are examined, & nothing else in the workspace is read

#### Scenario: Nested config ignored

- **GIVEN** a workspace with no config at its root & a `doup.yaml` in `examples/`
- **WHEN** dependencies are discovered
- **THEN** there are none, & there is no error

#### Scenario: Invalid config

- **GIVEN** a `doup.yaml` whose `platform` is missing
- **WHEN** dependencies are discovered
- **THEN** discovery fails with `InvalidWorkspace` naming `doup.yaml` & what is wrong with it

#### Scenario: Unknown settings

- **GIVEN** the plugin is configured with `github_token` & `goproxy`
- **WHEN** dependencies are discovered
- **THEN** they are ignored & discovery succeeds

### Requirement: Image plugins with a version are dependencies

The platform & every ecosystem of the repo config whose `use` is an OCI image with a version range or an exact stable
tag SHALL each be a dependency. A plugin with no version (so its tag is `latest`, whether implied or written), an exact
pre-release tag (`1.0.0-rc.1`), one pinned to a digest & a script SHALL NOT be dependencies. Nor SHALL the implicit
`doup` ecosystem doup adds, as it isn't in the file.

#### Scenario: A range & an exact tag

- **GIVEN** `platform.use: github@^0.1` & `ecosystems: [{use: go:0.1.4}]`
- **WHEN** dependencies are discovered
- **THEN** there are two: the platform's image with the range `^0.1` & the ecosystem's image with the tag `0.1.4`

#### Scenario: Left alone

- **GIVEN** ecosystems `use: go`, `use: go:0.2.0-rc.1`, `use: ghcr.io/acme/npm@sha256:<64 hex>` & `use:
  ./plugins/mine.ts`
- **WHEN** dependencies are discovered
- **THEN** none of them is a dependency

### Requirement: A dependency is an image

A dependency SHALL be named by its image repository with a short name expanded, eg:
`ghcr.io/brad-jones/doup-openspec/ecosystem-go` for `go`, & its registry SHALL be null. Plugins that use the same image
SHALL be one dependency with an occurrence each, whatever versions they declare.

#### Scenario: Short name expanded

- **GIVEN** `use: go@^0.1`
- **WHEN** dependencies are discovered
- **THEN** the dependency's name is `ghcr.io/brad-jones/doup-openspec/ecosystem-go` & its registry is null

#### Scenario: Same image twice

- **GIVEN** two ecosystems that use `ghcr.io/acme/npm@^1` & `ghcr.io/acme/npm@^2`
- **WHEN** dependencies are discovered
- **THEN** there is one dependency, with two occurrences

### Requirement: An occurrence

An occurrence SHALL name the repo config file as its `manifestPath` & the `doup.lock` beside it, whatever the config's
file name, as its `lockPath`, or null when there is none. Its `currentVersion` SHALL be the version as declared (`^0.1`
or `0.1.4`) & its `lockedVersion` the tag the lock records for that declaration, null without one.

#### Scenario: Locked occurrence

- **GIVEN** `use: go@^0.1` in `doup.yaml` & a `doup.lock` locking `^0.1` of that image to `0.1.3`
- **WHEN** dependencies are discovered
- **THEN** the occurrence has manifest `doup.yaml`, lock `doup.lock`, declared `^0.1` & locked `0.1.3`

### Requirement: A dependency's current version

A dependency's `currentVersion` SHALL be the lowest of its occurrences' versions, where an occurrence's version is its
`lockedVersion` when it has one, else the lowest version its declaration names, completed with zeros (`^0.1` names
`0.1.0`).

#### Scenario: Locked range

- **GIVEN** `use: go@^0.1`, & a `doup.lock` locking `^0.1` of that image to `0.1.3`
- **WHEN** dependencies are discovered
- **THEN** the dependency's current version is `0.1.3`

#### Scenario: Mixed occurrences

- **GIVEN** two plugins of one image, `^0.1` locked to `0.1.3` & the exact tag `0.1.0`
- **WHEN** dependencies are discovered
- **THEN** the dependency's current version is `0.1.0`

#### Scenario: No lock file

- **GIVEN** `use: go@^0.1` & no `doup.lock`
- **WHEN** dependencies are discovered
- **THEN** the occurrence has a null `lockPath` & `lockedVersion`, & the dependency's current version is `0.1.0`

### Requirement: Discovery needs no network

Discovery SHALL only read files in the workspace & SHALL NOT reach any registry.

#### Scenario: Offline

- **GIVEN** a container with no network
- **WHEN** dependencies are discovered
- **THEN** discovery succeeds
