# Spec Delta

## MODIFIED Requirements

### Requirement: Fetch release notes

`fetchReleaseNotes` SHALL take a dependency & a target version, & return a note for each version after the current one
up to the target. Each note SHALL have a version unique within the dependency, a URL a person can read it at & its body.
A note's body SHALL be null when the version was published but the plugin has no notes for it, so the host may fill it
in from a notes plugin.

#### Scenario: Notes up to the target

- **GIVEN** a dependency at `1.2.3`, with `1.3.0` & `1.4.0` published
- **WHEN** `fetchReleaseNotes` is called with target `1.4.0`
- **THEN** it returns notes for `1.3.0` & `1.4.0`, each with its URL & only its own body

#### Scenario: Version without notes

- **GIVEN** a dependency at `1.2.3`, with `1.3.0` published but no notes the plugin can read for it
- **WHEN** `fetchReleaseNotes` is called with target `1.3.0`
- **THEN** it returns a note for `1.3.0` with its URL & a null body

## ADDED Requirements

### Requirement: Resolve the sources of release notes

`resolveSources` is optional. It SHALL take a dependency & some of its versions, & return where their notes can be
found: a list of sources, each naming one of the plugin's notes plugins, holding a source for it & listing the versions
it covers, each one of the versions given, exactly as given. A version SHALL be in at most one source, & a version no
source covers is left without notes. A plugin that doesn't implement it SHALL fail with "unsupported".

#### Scenario: One source

- **GIVEN** a dependency whose repository is `https://github.com/serde-rs/serde` & a notes plugin named `github`
- **WHEN** `resolveSources` is called with versions `1.3.0` & `1.4.0`
- **THEN** it returns one source naming `github`, holding that repository, & covering `1.3.0` & `1.4.0`

#### Scenario: Sources differ by version

- **GIVEN** a dependency whose `1.x` versions live in one repository & whose `2.x` versions live in another
- **WHEN** `resolveSources` is called with versions `1.9.0` & `2.0.0`
- **THEN** it returns two sources, one covering `1.9.0` & the other `2.0.0`

#### Scenario: No source known

- **WHEN** `resolveSources` is called for a dependency whose source the plugin can't find
- **THEN** it returns no sources, without failing

#### Scenario: Not implemented

- **GIVEN** an ecosystem plugin that doesn't implement `resolveSources`
- **WHEN** it is called
- **THEN** it fails with an "unsupported" error

### Requirement: An ecosystem declares its notes plugins in its image

An ecosystem plugin's image SHALL declare each notes plugin it depends on as an image label `dev.doup.notes.<name>`,
where `<name>` matches `[a-z][a-z0-9-]*` & is what `resolveSources` names it by. The label's value SHALL be the notes
plugin's image pinned by digest, eg: `ghcr.io/acme/notes-github@sha256:<64 hex>`, or a local image ID (`sha256:` & 64
hex chars).

#### Scenario: Declared notes plugin

- **GIVEN** an ecosystem image labelled `dev.doup.notes.github=ghcr.io/acme/notes-github@sha256:<64 hex>`
- **WHEN** its `resolveSources` names `github`
- **THEN** the notes plugin it means is `ghcr.io/acme/notes-github@sha256:<64 hex>`

#### Scenario: No notes plugins

- **GIVEN** an ecosystem image with no `dev.doup.notes.` label
- **WHEN** it is used
- **THEN** it has no notes plugins, & its notes are only its own
