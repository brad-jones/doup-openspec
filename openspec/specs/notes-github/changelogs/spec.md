# notes-github/changelogs Specification

## Purpose

Defines how the GitHub notes plugin takes release notes from a repository's changelog files when a version has no
release: where it looks, how it finds a version's section, & the limits it keeps to.

## Requirements

### Requirement: Where changelogs are looked for

For versions left without a release, the plugin SHALL look for a `CHANGELOG.md` in the source's `directory` when it has
one, then in the repository's root, & use the first that has a section for each version, & no later one for it. It SHALL
read each at the source's `ref`, or the default branch, & no other file. It SHALL stop once every version has a note.

#### Scenario: Package changelog first

- **GIVEN** `directory` is `crates/foo`, & both `crates/foo/CHANGELOG.md` & `CHANGELOG.md` have a section for `1.2.3`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3` & there is no release
- **THEN** the note is the section of `crates/foo/CHANGELOG.md`

#### Scenario: Falls back to the root

- **GIVEN** `crates/foo/CHANGELOG.md` has no section for `1.2.3` but `CHANGELOG.md` has
- **WHEN** `fetchReleaseNotes` is called for `1.2.3`
- **THEN** the note is the section of `CHANGELOG.md`

#### Scenario: No changelog in the directory

- **GIVEN** `directory` is `crates/foo`, which has no `CHANGELOG.md`, & the root has a section for `1.2.3`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3` with no release
- **THEN** the note is the section of `CHANGELOG.md`

#### Scenario: Unknown ref

- **GIVEN** `ref` names no branch, tag or commit of the repository
- **WHEN** a changelog is read for a version without a release
- **THEN** it returns no note for it, without failing

#### Scenario: Not a file

- **GIVEN** `CHANGELOG.md` is a directory
- **WHEN** a changelog is read for a version without a release
- **THEN** it returns no note for it, without failing

#### Scenario: No changelog

- **GIVEN** the repository has no `CHANGELOG.md`
- **WHEN** `fetchReleaseNotes` is called for a version without a release
- **THEN** it returns no note for it, without failing

### Requirement: A version's section

A section SHALL start at an ATX Markdown heading (`## Title`), of any level & outside fenced code, whose first word that
is a version is the requested version, whether it is written `1.2.3`, `v1.2.3`, `[1.2.3]`, `pkg@1.2.3` or `(v1.2.3)`. It
SHALL run until the next heading of the same or a higher level, so a version's sub headings, eg: `### Patch Changes`,
are included.

#### Scenario: Keep a Changelog

- **GIVEN** a changelog with `## [1.2.3] - 2024-01-31` followed by `### Added` & text, & then `## [1.2.2] - 2024-01-01`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3`
- **THEN** the body is the `### Added` sub section & its text, & nothing of `1.2.2`

#### Scenario: Heading forms

- **GIVEN** sections headed `## pkg@1.2.3`, `## [1.3.0](https://example.com/compare) (2024-02-01)` & `## 1.4.0-rc.1`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3`, `1.3.0` & `1.4.0-rc.1` with no releases
- **THEN** each version has the note of its own section

#### Scenario: Heading with two versions

- **GIVEN** a heading `## 1.3.0 (replaces 1.2.9)`
- **WHEN** `fetchReleaseNotes` is called for `1.2.9` & `1.3.0`
- **THEN** the section is the note of `1.3.0` only

#### Scenario: Setext headings

- **GIVEN** a changelog whose versions are headed `1.2.3` underlined with `=====`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3` with no release
- **THEN** it returns no note for it, without failing

#### Scenario: Code that looks like a heading

- **GIVEN** a fenced code block inside a section holds a line starting with `## `
- **WHEN** the section is read
- **THEN** that line neither starts nor ends a section

### Requirement: A section's body

The note's body SHALL be the section without its heading, trimmed. A version whose section is blank SHALL have no note
from that changelog.

#### Scenario: Blank section

- **GIVEN** a heading `## 1.2.3` directly followed by `## 1.2.2`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3` with no release
- **THEN** it returns no note for it

### Requirement: Link to the section

A note taken from a changelog SHALL link to the heading of its section in the changelog on GitHub, at the `ref` or the
default branch, using the anchor GitHub gives the heading, including the suffix it gives repeated headings.

#### Scenario: Anchor

- **GIVEN** the heading `## [1.2.3] - 2024-01-31` of `CHANGELOG.md` in `acme/foo`
- **WHEN** its note is returned
- **THEN** its URL is `https://github.com/acme/foo/blob/HEAD/CHANGELOG.md#123---2024-01-31`

#### Scenario: Repeated heading

- **GIVEN** a changelog with two headings `## 1.2.3`, one under `# Core` & one under `# Extras`
- **WHEN** the note of the second is returned
- **THEN** its URL ends with `#123-1`

#### Scenario: Package changelog

- **GIVEN** `directory` is `crates/foo` & the section is in `crates/foo/CHANGELOG.md`
- **WHEN** its note is returned
- **THEN** its URL is `https://github.com/acme/foo/blob/HEAD/crates/foo/CHANGELOG.md#<anchor>`

### Requirement: Large changelogs

The plugin SHALL read a changelog of any size GitHub can serve, but no more than 16 MiB of it. A section that runs to
the end of what was read, when the changelog is larger, may be incomplete & SHALL be returned shortened, with a link to
its full section.

#### Scenario: Changelog over 1 MB

- **WHEN** the changelog is larger than 1 MB
- **THEN** a version's note is still taken from its section

#### Scenario: Cut section

- **GIVEN** a changelog over 16 MiB whose requested section runs past the limit
- **WHEN** its note is returned
- **THEN** it ends with `[See the full release notes](<url>)`, the url being its section's

### Requirement: Body size of sections

A section's body longer than 16 KiB SHALL be cut at a line break within that size & end with `[See the full release
notes](<url>)`, the url being its section's, as releases' bodies are.

#### Scenario: Long section

- **GIVEN** a section of 100 KiB
- **WHEN** its note is returned
- **THEN** the body is under 17 KiB & ends with a link to the section

### Requirement: Changelog failures

A failed request for a changelog other than the file or the repository being absent SHALL fail the call with `Http`, &
an answer the plugin can't read with `InvalidResponse`, as for releases.

#### Scenario: Refused

- **WHEN** GitHub refuses a request for a changelog because of a rate limit
- **THEN** the call fails with `Http`
