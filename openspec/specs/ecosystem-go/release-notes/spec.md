# ecosystem-go/release-notes Specification

## Purpose

Defines the release history returned by the Go plugin for module updates, major migrations and Go releases.

## Requirements

### Requirement: One note per version

`fetchReleaseNotes` SHALL return one entry per distinct published version after the canonical current version through
the target inclusive, in ascending order across the relevant module paths. Each entry SHALL contain the version, a
human-readable URL & only that version's notes. A pseudo-version target SHALL be included even if absent from tag lists;
unpublished intermediate commits SHALL NOT be invented.

#### Scenario: Crossing a major

- **GIVEN** `v1.2.0` in use and published `v1.3.0`, `v2.0.0`, `v2.1.0` & `v2.2.0`
- **WHEN** requesting notes through `v2.1.0`
- **THEN** the versions are exactly `v1.3.0`, `v2.0.0`, `v2.1.0`, each once

### Requirement: Official Go history

The `go` & `toolchain` dependencies SHALL use official Go release notes for new language releases and release history
entries for patches. Each entry SHALL identify the exact release without a `go` prefix in its version.

#### Scenario: Patch notes

- **WHEN** requesting notes from `1.27.4` through `1.27.5`
- **THEN** the sole entry is for `1.27.5` and links to its official release history

### Requirement: Module notes are left to the notes plugin

For a module the plugin SHALL NOT read release notes itself. `fetchReleaseNotes` SHALL return each version of a module
with its `https://pkg.go.dev/<path>@<version>` URL & a null body, so the host asks the plugin's GitHub notes plugin,
`github`, for the notes.

#### Scenario: No request to GitHub

- **WHEN** `fetchReleaseNotes` is called for a module, whether or not GitHub has a release for the version
- **THEN** every entry has a null body & a `pkg.go.dev` link, & no request is made to GitHub

### Requirement: Module sources

`resolveSources` SHALL name `github` for every requested version of a module whose origin is on GitHub. It SHALL give
each source the repository, the module's directory in it (omitted for a root module) & the module's tag prefix, so a
multi-module repository's tags are respected, including when a vanity module path maps to a known repository. It SHALL
NOT attribute a different module's release to it.

#### Scenario: Two tags with the same version

- **GIVEN** a submodule under `service/s3` of `github.com/acme/sdk`
- **WHEN** `resolveSources` is called for `v1.2.3`
- **THEN** the source is `github.com/acme/sdk` with `directory` & `tagPrefixes` of `service/s3`, so the repository's own
  `v1.2.3` is never taken for it

#### Scenario: Vanity module path

- **WHEN** the module source reports that `example.org/vanity` has its origin in `https://github.com/acme/repo`, in the
  directory `sub`
- **THEN** its source is `acme/repo`'s `sub` directory, tag prefix `sub`

#### Scenario: Root module

- **GIVEN** `github.com/acme/lib`, whose module is at the root of its repository
- **WHEN** `resolveSources` is called for `v1.2.3`
- **THEN** the source has no `directory` & the empty tag prefix, so the repository's bare `v1.2.3` is its tag

#### Scenario: Incompatible version

- **WHEN** `resolveSources` is called for `v2.0.0+incompatible` of a module without a `/v2` path
- **THEN** the source covers `v2.0.0+incompatible` exactly as given

#### Scenario: Official Go subrepository

- **WHEN** `resolveSources` is called for a version of `golang.org/x/text`
- **THEN** the repository is `golang/text`

#### Scenario: Not on GitHub

- **WHEN** the module's origin is another forge, or the module source reports none
- **THEN** `resolveSources` returns no source for it & its versions stay without notes

### Requirement: Sources across major versions

A module whose major versions have different module paths SHALL have each requested version resolved against the path
that version belongs to, & versions that share a source SHALL be grouped in one. A pseudo-version SHALL be a source of
its own, holding its commit as `ref`. `resolveSources` SHALL name only the versions it was given, exactly as given, each
in at most one source. The `go` & `toolchain` dependencies SHALL have no sources.

#### Scenario: Major versions in two repositories

- **GIVEN** `example.org/lib` at `v1` in one repository & `example.org/lib/v2` at `v2` in another
- **WHEN** `resolveSources` is called for `v1.3.0` & `v2.0.0`
- **THEN** it returns two sources, each covering one of the versions & holding its own repository

#### Scenario: Pseudo-version

- **WHEN** `resolveSources` is called for `v0.0.0-20240101000000-abcdef123456`
- **THEN** its source holds `abcdef123456` as `ref`

#### Scenario: Version of no path

- **WHEN** `resolveSources` is called for a version that is malformed, or that no module path of the dependency accepts
- **THEN** it fails with `InvalidInput` & returns no sources, as `fetchReleaseNotes` does for an unknown release

#### Scenario: Go itself

- **WHEN** `resolveSources` is called for the `go` dependency
- **THEN** it returns no source

### Requirement: Missing notes and service failures

Where there is no version-specific text the plugin SHALL return the entry with a null body and a link to that version,
not omit the entry. Failed requests to the module source or the Go release feed, other than confirmed absence, SHALL
fail the call with `Http`, and malformed responses with `InvalidResponse`.

#### Scenario: Version without text

- **WHEN** the Go release history has a patch release with no text of its own
- **THEN** the version is present with a null body and a link to the release history

#### Scenario: Malformed module origin

- **WHEN** the module source answers a request for a module's origin with malformed data
- **THEN** `resolveSources` fails with `InvalidResponse`

#### Scenario: Module source failure

- **WHEN** the module source answers a request for a module's origin with a server error
- **THEN** `resolveSources` fails with `Http`, & the host lists those versions without notes
