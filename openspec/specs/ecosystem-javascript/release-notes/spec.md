# ecosystem-javascript/release-notes Specification

## Purpose

Defines the release history the JavaScript plugin returns & how it points the host at the notes of each version.

## Requirements

### Requirement: One note per published version

`fetchReleaseNotes` SHALL return one entry per eligible version (see versions) after the dependency's current version
through the target inclusive, in ascending order, each with the version & a URL that a person can read it at (the
version's page on `www.npmjs.com` for the default registry, else the registry's packument URL for the version), & a null
body, so the host asks `resolveSources` for where the notes are. The plugin SHALL NOT read any forge itself.

#### Scenario: Two versions

- **GIVEN** `1.2.3` in use & `1.3.0` & `1.4.0` published
- **WHEN** notes are requested through `1.4.0`
- **THEN** there are exactly two entries, `1.3.0` & `1.4.0`, each with a null body & the package's registry page for
  that version as its URL

### Requirement: GitHub source

`resolveSources` SHALL name the GitHub notes plugin, for the `repository` of the target version in its packument, in any
form the registry holds (a URL, `github:owner/name`, `owner/name`), with its `directory` when it has one, & cover every
version it was asked about. A package without a repository, or whose repository isn't on GitHub, SHALL have no source,
which is not an error.

#### Scenario: Shorthand repository

- **GIVEN** a packument whose `repository` is `github:acme/foo`
- **WHEN** sources are resolved
- **THEN** the source's repository is `github:acme/foo`, which the notes plugin understands as given

### Requirement: Tag prefixes

The source's `tagPrefixes` SHALL list the package's full name, its name without the scope & then the empty prefix, so a
monorepo's tags `@scope/pkg@1.2.3` & `pkg-v1.2.3` are found before a bare `v1.2.3`.

#### Scenario: Monorepo package

- **GIVEN** `@scope/pkg` whose packument gives repository `git+https://github.com/acme/mono.git` & directory
  `packages/pkg`
- **WHEN** sources are resolved for `1.3.0`
- **THEN** one source for `github`: repository `https://github.com/acme/mono`, directory `packages/pkg`, tag prefixes
  `["@scope/pkg", "pkg", ""]`, versions `["1.3.0"]`

#### Scenario: Unscoped package

- **WHEN** the package is `left-pad`
- **THEN** the tag prefixes are `["left-pad", ""]`

#### Scenario: No repository

- **WHEN** the package's packument has no repository
- **THEN** no source is returned & the versions are left without notes

### Requirement: Notes plugin declared by the image

The plugin's image SHALL declare the official GitHub notes plugin as its label `dev.doup.notes.github`, pinned by
digest, so that the host can run it with the plugin's config.

#### Scenario: Label

- **WHEN** the plugin's image is inspected
- **THEN** its `dev.doup.notes.github` label is an image pinned by digest (or a local image ID in a local build)
