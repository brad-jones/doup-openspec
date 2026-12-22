# ecosystem-cargo/release-notes Specification

## Purpose

Defines the release history the Cargo plugin returns for a crate & how it says where the notes can be read.

## Requirements

### Requirement: One entry per version

`fetchReleaseNotes` SHALL return one entry per eligible published version after the dependency's current version through
`to` inclusive, in ascending order, each with the version, a URL for that version & a null body, since the registry
publishes no notes. The URL SHALL be the crate version's page on crates.io, `https://crates.io/crates/<name>/<version>`,
or for an alternate registry the URL of the crate's index file, the same for every version.

#### Scenario: Range of versions

- **GIVEN** `serde` at `1.0.100` with `1.0.101`, `1.0.102` (yanked) & `1.0.103` published
- **WHEN** requesting notes through `1.0.103`
- **THEN** the entries are `1.0.101` & `1.0.103` with crates.io URLs & null bodies

#### Scenario: Registry failure

- **WHEN** the index request is refused
- **THEN** the call fails with `Http`, not entries claiming no notes exist

### Requirement: Sources for missing notes

`resolveSources` SHALL return, for a crates.io dependency whose crates.io metadata gives a `repository` on github.com,
one source naming the `github` notes plugin, holding that `repository` & the crate's name & the empty string as
`tagPrefixes`, & covering every version given.

#### Scenario: Repository on GitHub

- **GIVEN** crates.io gives `https://github.com/serde-rs/serde` as `serde`'s repository
- **WHEN** resolving sources for `1.0.101`
- **THEN** the result is one source for `github` with `repository` `https://github.com/serde-rs/serde`, `tagPrefixes`
  `["serde", ""]` & versions `["1.0.101"]`

### Requirement: No source

`resolveSources` SHALL return `[]` for a crate without a repository, with a repository elsewhere than github.com, from
an alternate registry or unknown to crates.io. It SHALL fail with `Http` or `InvalidResponse` when crates.io fails or
answers with something else, & SHALL send a `User-Agent` naming the plugin & its version.

#### Scenario: Other forge

- **WHEN** the repository is `https://gitlab.com/acme/x`
- **THEN** the result is `[]`

#### Scenario: crates.io down

- **WHEN** crates.io answers `503`
- **THEN** the call fails with `Http`

### Requirement: Notes plugin dependency

The plugin's image SHALL declare the official `github` notes plugin as its `dev.doup.notes.github` label, pinned by
digest, so that the host can call it for the versions left without a body.

#### Scenario: Label on the image

- **WHEN** the image's labels are read
- **THEN** `dev.doup.notes.github` is `github@sha256:<64 hex digits>` or a local image ID
