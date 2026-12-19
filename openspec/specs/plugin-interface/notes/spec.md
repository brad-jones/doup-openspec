# plugin-interface/notes Specification

## Purpose

Defines the notes plugin interface: how a plugin that knows where release notes are published (eg: a forge's releases &
changelogs) reads the notes of some versions of a source an ecosystem plugin pointed it at.

## Requirements

### Requirement: Fetch the release notes of a source

`fetchReleaseNotes` SHALL take a source & a list of versions, & return a note for each of those versions it finds notes
for. Each note SHALL have one of the given versions, exactly as given, a URL a person can read it at & its body, which
holds only that version's notes. A version it finds no notes for SHALL be left out, not failed.

#### Scenario: Some versions found

- **GIVEN** a source whose releases publish notes for `1.3.0` but not `1.4.0`
- **WHEN** `fetchReleaseNotes` is called with that source & versions `1.3.0` & `1.4.0`
- **THEN** it returns one note, for `1.3.0`, with its URL & only its own body

#### Scenario: Nothing found

- **WHEN** `fetchReleaseNotes` is called for versions none of which has notes
- **THEN** it returns no notes, without failing

### Requirement: A source is defined by the notes plugin

A source SHALL be an object whose members the notes plugin defines & documents, eg: a repository, a directory within it
& a tag prefix, & the ecosystem plugins that depend on it produce. A source the plugin can't use SHALL fail the call
with an "invalid input" error saying what is wrong.

#### Scenario: Unusable source

- **WHEN** `fetchReleaseNotes` is called with a source missing a member the plugin needs
- **THEN** it fails with an "invalid input" error naming the member

### Requirement: Failures to read notes are errors

A request that fails for any reason other than the notes being absent, eg: a rate limit or an unreachable service, SHALL
fail the call with an "HTTP" error, & a malformed answer from a service with an "invalid response" error, rather than
leave versions out as if they had no notes.

#### Scenario: Rate limited

- **WHEN** the service holding the notes refuses a request because of a rate limit
- **THEN** the call fails with an "HTTP" error

### Requirement: Notes plugins can't run tools

The notes interface SHALL import only `host.version` & `host.log`, & so SHALL NOT import `host.run`.

#### Scenario: Imports

- **WHEN** the notes document's imports are read
- **THEN** they are `host.version` & `host.log` only
