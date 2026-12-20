# ecosystem-doup/versions Specification

## Purpose

Defines which new versions the doup ecosystem plugin offers for a plugin image, & how it finds the release notes of the
versions in between.

## ADDED Requirements

### Requirement: Versions come from the image's tags

The plugin SHALL list the tags of the dependency's image repository & consider only those that are exact stable semver
versions: `1.2.3`, but not `v1.2.3`, `1.2`, `latest` or a pre-release. It SHALL reach the registry as the container's
network allows, with no credentials of its own. An unknown repository SHALL fail with `NotFound`, & any other registry
failure with `Http`, each naming the image & without any credential.

#### Scenario: Only releases count

- **GIVEN** an image with the tags `0.1.0`, `0.2.0-rc.1`, `v0.3.0`, `latest` & `0.2.0`
- **WHEN** its versions are looked up
- **THEN** only `0.1.0` & `0.2.0` are candidates

#### Scenario: Unknown repository

- **GIVEN** an image the registry doesn't know
- **WHEN** its versions are looked up
- **THEN** the call fails with `NotFound`

### Requirement: Next stays within what is declared

`next` SHALL be the highest candidate that every occurrence allows: a range allows the versions in it, an exact tag the
versions of a caret range on it (`0.1.4` allows `>=0.1.4 <0.2.0`, & `0.0.4` only itself). It SHALL be returned only when
some occurrence is behind it: an exact tag below it, a range whose locked version is below it, or a range with a lock
file that doesn't lock it yet. A range with no lock file is never behind.

#### Scenario: In range

- **GIVEN** `use: go@^0.1` locked to `0.1.3`, & the tags `0.1.3`, `0.1.5` & `0.2.0`
- **WHEN** its versions are looked up
- **THEN** `next` is `0.1.5`

#### Scenario: Exact tag

- **GIVEN** `use: go:0.1.4` & the tags `0.1.4`, `0.1.9` & `0.2.0`
- **WHEN** its versions are looked up
- **THEN** `next` is `0.1.9`

#### Scenario: Already locked at the newest

- **GIVEN** `use: go@^0.1` locked to `0.1.5`, & `0.1.5` the highest tag in range
- **WHEN** its versions are looked up
- **THEN** the result is null

#### Scenario: No lock file

- **GIVEN** `use: go@^0.1`, no `doup.lock` & the tags `0.1.3` & `0.1.5`
- **WHEN** its versions are looked up
- **THEN** the result is null

#### Scenario: Lock file without the entry

- **GIVEN** `use: go@^0.1`, a `doup.lock` with no entry for it & the tags `0.1.3` & `0.1.5`
- **WHEN** its versions are looked up
- **THEN** `next` is `0.1.5`

### Requirement: Latest goes beyond what is declared

`latest` SHALL be the highest candidate when some occurrence doesn't allow it & it is above the dependency's current
version, else it SHALL be left out. When there is neither a `next` nor a `latest` the lookup SHALL return null. When
there is only a `latest`, `next` SHALL be the dependency's current version, which the host reads as no next.

#### Scenario: A newer minor outside the range

- **GIVEN** `use: go@^0.1` locked to `0.1.5` with the tags `0.1.5` & `0.2.1`
- **WHEN** its versions are looked up
- **THEN** `next` is `0.1.5`, the current version, & `latest` is `0.2.1`

#### Scenario: Both

- **GIVEN** `use: go@^0.1` locked to `0.1.3` with the tags `0.1.3`, `0.1.5` & `0.2.1`
- **WHEN** its versions are looked up
- **THEN** `next` is `0.1.5` & `latest` is `0.2.1`

#### Scenario: Up to date

- **GIVEN** `use: go:0.2.1` with `0.2.1` the highest tag
- **WHEN** its versions are looked up
- **THEN** the result is null

### Requirement: A note for every version, without a body

`fetchReleaseNotes` SHALL return a note for every candidate above the dependency's current version up to & including the
version asked for, in ascending order, each with a null body & a `url` of `https://` followed by the image repository.
The plugin SHALL NOT read release notes itself.

#### Scenario: Versions in between

- **GIVEN** a dependency at `0.1.3` with the tags `0.1.3` to `0.1.6`
- **WHEN** notes up to `0.1.5` are fetched
- **THEN** there are notes for `0.1.4` & `0.1.5`, each with a null body

### Requirement: Notes sources come from the image's source label

`resolveSources` SHALL read the `org.opencontainers.image.source` label of the newest version asked for. When it is a
`https://github.com/<owner>/<name>` URL it SHALL return one `github` source covering every version asked for, whose
`repository` is that URL & whose `tagPrefixes` are the last path segment of the image repository & the empty prefix. A
missing label, or one that isn't such a URL, SHALL give no sources, & no error.

#### Scenario: An official image

- **GIVEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-go` whose label is `https://github.com/brad-jones/doup-openspec`
- **WHEN** sources for `0.1.4` & `0.1.5` are resolved
- **THEN** one source is returned: `github`, with `repository` `https://github.com/brad-jones/doup-openspec`,
  `tagPrefixes` `["ecosystem-go", ""]` & both versions

#### Scenario: No label

- **GIVEN** an image without a source label
- **WHEN** sources are resolved
- **THEN** there are none, & there is no error

#### Scenario: Another forge

- **GIVEN** an image whose source label is `https://gitlab.com/acme/plugin`
- **WHEN** sources are resolved
- **THEN** there are none, & there is no error

### Requirement: The image declares its notes plugin

The plugin's image SHALL declare the official `github` notes plugin with the label `dev.doup.notes.github`, pinned as
[ADR-0048](../../../../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md) says.

#### Scenario: Notes filled in by the host

- **GIVEN** `use: go@^0.1` locked to `0.1.3` & a GitHub release for `0.1.4` of the image's source repository
- **WHEN** the host updates it to `0.1.4`
- **THEN** the pull request shows the release's notes, read by the `github` notes plugin
