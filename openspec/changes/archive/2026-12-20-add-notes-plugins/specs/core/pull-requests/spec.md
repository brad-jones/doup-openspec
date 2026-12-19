# Spec Delta

## MODIFIED Requirements

### Requirement: Release notes are fetched once per dependency

A dependency's release notes SHALL be fetched once, up to its newest update's version, & filled in from its ecosystem's
notes plugins once per source, & shared by its updates. Each pull request SHALL only show the notes of versions up to
its own, newest first. Notes whose version, or the update's, can't be read as a version SHALL be kept, after the rest,
in the order given. A version SHALL be read leniently: a leading `v` is ignored & a missing minor or patch is `0`.

#### Scenario: Shared notes

- **GIVEN** `serde` at `1.2.3` with updates to `1.4.0` & `2.0.0`, & notes for `1.3.0`, `1.4.0` & `2.0.0`
- **WHEN** both pull requests are built
- **THEN** the notes are fetched once, the `1.4.0` pull request shows `1.4.0` then `1.3.0`, & the `2.0.0` one shows all
  three, newest first

#### Scenario: Lenient versions

- **GIVEN** notes for `v1.3` & `nightly`, & an update to `1.4.0`
- **WHEN** the body is built
- **THEN** `v1.3` is shown as `1.3.0`'s notes & `nightly` is kept after it

#### Scenario: Filled in once

- **GIVEN** `serde` with updates to `1.4.0` & `2.0.0`, whose ecosystem returned `1.4.0` without a body
- **WHEN** both pull requests are built
- **THEN** its sources are resolved once & each source's notes plugin is called once, not once per pull request, & both
  pull requests show the filled in `1.4.0` notes

### Requirement: Missing release notes never fail a pull request

When a dependency's release notes can't be fetched, its pull requests SHALL still be created or updated, their bodies
saying the release notes couldn't be fetched, & a warning SHALL be logged. When they can't be filled in, because
resolving their sources fails or a notes plugin can't be loaded, started or called, the versions concerned SHALL be left
without notes & a warning SHALL be logged.

#### Scenario: Notes unavailable

- **GIVEN** an ecosystem plugin whose release notes lookup fails
- **WHEN** an update is created
- **THEN** its pull request is opened, saying the release notes couldn't be fetched

#### Scenario: Notes plugin fails

- **GIVEN** an ecosystem that returned `1.4.0` without a body & a source for it naming its notes plugin `github`
- **WHEN** `github`'s `fetchReleaseNotes` fails
- **THEN** a warning naming the plugin is logged, & the pull request is opened listing `1.4.0` without notes

#### Scenario: Resolving sources fails

- **GIVEN** an ecosystem that returned `1.4.0` without a body
- **WHEN** its `resolveSources` fails
- **THEN** a warning naming the ecosystem is logged, no notes plugin is loaded, & the pull request is opened listing
  `1.4.0` without notes

#### Scenario: Unknown notes plugin

- **WHEN** an ecosystem's `resolveSources` names a notes plugin its image doesn't declare
- **THEN** a warning naming the ecosystem & the name is logged, the versions of that source are left without notes, &
  the other sources are still used

## ADDED Requirements

### Requirement: Notes plugins fill in missing release notes

When an ecosystem returns notes with a null or blank body, its `resolveSources` SHALL be called once with exactly those
versions, then each source's notes plugin once with its source & versions. A note it returns SHALL replace the empty
note's URL & body. Notes with a body SHALL never be sent to a notes plugin nor replaced. When every note has a body,
`resolveSources` SHALL NOT be called.

#### Scenario: Gap filled

- **GIVEN** an ecosystem returning `1.3.0` with a body & `1.4.0` without one, & a source for `1.4.0` naming `github`
- **WHEN** the release notes are fetched
- **THEN** `github` is asked for `1.4.0` only, & its note's URL & body are shown for `1.4.0`, & the ecosystem's for
  `1.3.0`

#### Scenario: Blank ecosystem note

- **GIVEN** an ecosystem returning `1.4.0` with a body of only whitespace
- **WHEN** the release notes are fetched
- **THEN** `1.4.0` is sent to `resolveSources`, & shown without notes if no notes plugin fills it in

#### Scenario: Nothing missing

- **GIVEN** an ecosystem returning a body for every version
- **WHEN** the release notes are fetched
- **THEN** `resolveSources` isn't called & no notes plugin is started

#### Scenario: Unsupported

- **GIVEN** an ecosystem returning `1.4.0` without a body whose `resolveSources` is unsupported
- **WHEN** the release notes are fetched
- **THEN** `1.4.0` is left without notes, & no warning is logged

### Requirement: Only the versions asked for are filled in

A source's version that wasn't asked for, or that an earlier source already covers, SHALL be ignored, as SHALL a note
from a notes plugin for a version its source didn't cover, or for a version it already returned a note for, or a note
whose body is blank. A source left with no versions SHALL be skipped, its notes plugin neither loaded nor called.

#### Scenario: Version not asked for

- **GIVEN** `resolveSources` asked for `1.4.0`, & a source covering `1.4.0` & `9.9.9`
- **WHEN** the notes are filled in, & its notes plugin returns notes for both anyway
- **THEN** its notes plugin is only asked for `1.4.0`, & only `1.4.0`'s note is used

#### Scenario: Version in two sources

- **GIVEN** two sources both covering `1.4.0`
- **WHEN** the notes are filled in
- **THEN** only the first source's notes plugin is asked for `1.4.0`

#### Scenario: Blank note

- **WHEN** a notes plugin returns `1.4.0` with a body of only whitespace
- **THEN** `1.4.0` is left without notes

#### Scenario: Source left empty

- **GIVEN** two sources, the second naming `gitlab` & covering only `1.4.0`, which the first already covers
- **WHEN** the notes are filled in
- **THEN** `gitlab` is neither loaded nor called

### Requirement: Versions without notes are listed

A version left without notes SHALL still be shown in the body, headed by its version & linking to its URL, saying no
release notes were found for it.

#### Scenario: No notes found

- **GIVEN** an ecosystem returning `1.4.0` without a body, & no notes plugin finding notes for it
- **WHEN** the pull request's body is built
- **THEN** it has a section for `1.4.0` linking to the ecosystem's URL & saying no release notes were found
