# notes-github/source Specification

## Purpose

Defines the source the GitHub notes plugin takes from an ecosystem plugin: how a GitHub repository, a package's
directory & its tags are described, so that ecosystems with different tag & monorepo conventions can all use it.

## Requirements

### Requirement: Source members

A source SHALL be an object with a required string `repository` & the optional members `directory`, `tagPrefixes` &
`ref`. It SHALL ignore any other member. `fetchReleaseNotes` SHALL return a note for a version of the source only, & the
version SHALL be returned exactly as given.

#### Scenario: Minimal source

- **GIVEN** a source whose only member is `repository`, `https://github.com/acme/foo`
- **WHEN** `fetchReleaseNotes` is called for `1.3.0`
- **THEN** it looks for the release & changelog section of `1.3.0`, or of `v1.3.0`, in `acme/foo`

#### Scenario: Version as given

- **GIVEN** a repository that tags `v1.3.0`
- **WHEN** `fetchReleaseNotes` is called for `1.3.0`
- **THEN** the note's version is `1.3.0`, not `v1.3.0`

### Requirement: Repository forms

`repository` SHALL be accepted as a GitHub URL as registries publish them, with or without `www.`: `https:`, `http:`,
`git:`, `ssh://git@` & `git+` forms, `git@host:owner/name`, & the shorthands `owner/name` & `github:owner/name`.
Anything after the repository (`/tree/main/crates/foo`, a query, a fragment) & a `.git` suffix SHALL be ignored.

#### Scenario: Registry forms

- **WHEN** `repository` is `git+ssh://git@github.com/acme/foo.git`, `github:acme/foo`,
  `https://github.com/acme/foo/tree/main/crates/foo` or `acme/foo`
- **THEN** each names the repository `acme/foo`

### Requirement: Repository host & names

A repository URL SHALL be on the configured GitHub host. The owner & the name SHALL each be non-empty & hold only
letters, digits, `-`, `_` & `.`.

#### Scenario: Another host

- **WHEN** `repository` is `https://gitlab.com/acme/foo`
- **THEN** the call fails with `InvalidInput` naming `repository`

#### Scenario: Unsafe name

- **WHEN** `repository` is `acme/foo bar`
- **THEN** the call fails with `InvalidInput` naming `repository`

### Requirement: A package's directory

`directory`, when present, SHALL be a path within the repository where the package lives, eg: `crates/foo`, with or
without a leading `./` & a trailing `/`. `.` & an empty `directory` mean the repository's root. A `directory` that is
absolute, has a `..` segment, or holds a control character SHALL be unusable, & it SHALL be escaped wherever it is
requested or linked. It SHALL only select where a package's changelog is looked for: it never changes which tags are
matched.

#### Scenario: Directory outside the repository

- **WHEN** `directory` is `../other`
- **THEN** the call fails with `InvalidInput` naming `directory`

### Requirement: Tag prefix list

`tagPrefixes`, when present, SHALL be a list of at least one string, in order of preference, & defaults to one empty
prefix. An empty list SHALL be unusable, & a repeated prefix counts once.

#### Scenario: No prefixes

- **WHEN** `tagPrefixes` is an empty list
- **THEN** the call fails with `InvalidInput` naming `tagPrefixes`

### Requirement: Tag prefixes

A tag SHALL belong to a version when it is the version, with or without a leading `v`, after one of the prefixes & one
of the separators `@`, `-`, `_` or `/`, or, after the empty prefix, with nothing before it. A prefix SHALL be able to
hold `/`, eg: `service/s3`. A tag that belongs to no listed prefix SHALL NOT be attributed to the version.

#### Scenario: Monorepo tags

- **GIVEN** `tagPrefixes` of `["service/s3"]` & tags `service/s3/v1.2.3` & `v1.2.3`
- **WHEN** `fetchReleaseNotes` is called for `v1.2.3`
- **THEN** the note is that of `service/s3/v1.2.3`, never of `v1.2.3`

#### Scenario: Package named tags

- **GIVEN** `tagPrefixes` of `["@scope/pkg", "pkg", ""]` & tags `pkg@1.2.3` & `v1.2.3`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3`
- **THEN** the note is that of `pkg@1.2.3`, as `pkg` comes before the empty prefix

### Requirement: What a version is

A version, & the remainder of a tag after its prefix, SHALL be a semantic version of three numeric parts,
`major.minor.patch`, without leading zeros & optionally a `-prerelease`, after an optional `v`. Anything else, eg: `1.2`
or `1.2.3.4`, SHALL NOT equal a version, in tags or in changelog headings.

#### Scenario: Two parts

- **GIVEN** a release `v1.2` & a heading `## 1.2`
- **WHEN** `fetchReleaseNotes` is called for `1.2.0`
- **THEN** neither is taken for `1.2.0`

### Requirement: Lenient tag matching

Prefixes & a leading `v` SHALL match case insensitively, with `-` & `_` equal, as Cargo treats them. Build metadata
(`+...`) SHALL be ignored in both the version & the tag.

#### Scenario: Crate names

- **GIVEN** `tagPrefixes` of `["my-crate"]` & a tag `My_Crate-1.2.3`
- **WHEN** `fetchReleaseNotes` is called for `1.2.3`
- **THEN** the tag belongs to the version

#### Scenario: Build metadata

- **GIVEN** a tag `v2.0.0`
- **WHEN** `fetchReleaseNotes` is called for `v2.0.0+incompatible`
- **THEN** the tag belongs to the version

### Requirement: A fixed revision

`ref`, when present, SHALL be a branch, tag or commit of the repository that changelogs are read at, instead of the
default branch, eg: the commit of a pseudo-version, where no release exists. It SHALL be non-empty, without whitespace,
control characters or a `..` segment, & SHALL be escaped wherever it is requested or linked, so a `ref` with a `/` or a
`?` can't change what is requested.

#### Scenario: A commit

- **GIVEN** `ref` is a commit
- **WHEN** a changelog is read
- **THEN** its content & the link to its section are at that commit

#### Scenario: A ref with a slash

- **GIVEN** `ref` is `release/1.x`
- **WHEN** a changelog is read
- **THEN** it is read at the branch `release/1.x`, & its link is `.../blob/release/1.x/CHANGELOG.md#<anchor>`

#### Scenario: A ref that is unsafe

- **WHEN** `ref` is `../x` or holds a space
- **THEN** the call fails with `InvalidInput` naming `ref`

#### Scenario: A tag or a branch

- **GIVEN** `ref` is `release-1.x`
- **WHEN** a changelog is read
- **THEN** its content & the link to its section are at `release-1.x`

### Requirement: Requested versions

The plugin SHALL accept prereleases, eg: `1.3.0-rc.1`, as versions, & SHALL return one note at most for a version asked
for more than once, in the order the versions were first given. Versions are the same when they are equal without a
leading `v` (or `V`) & without build metadata, & the spelling returned is the first given.

#### Scenario: Prerelease

- **GIVEN** a release `v1.3.0-rc.1`
- **WHEN** `fetchReleaseNotes` is called for `1.3.0-rc.1`
- **THEN** the note is of that release, & never of the release `v1.3.0`

#### Scenario: Repeated version

- **WHEN** `fetchReleaseNotes` is called for `1.3.0`, `1.2.0` & `1.3.0`
- **THEN** the notes are of `1.3.0` then `1.2.0`, once each

#### Scenario: Same version spelled twice

- **WHEN** `fetchReleaseNotes` is called for `v1.3.0` & `1.3.0+build`
- **THEN** there is one note at most, with the version `v1.3.0`

### Requirement: Unusable sources & versions

A source without a string `repository`, with a member of another type or value than described, or a version that isn't a
semantic version, optionally with a leading `v`, SHALL fail the call with `InvalidInput` saying which member or version.
It SHALL do so before any request is sent.

#### Scenario: Missing repository

- **WHEN** the source has no `repository`
- **THEN** the call fails with `InvalidInput` naming `repository`, & nothing was requested

#### Scenario: Not a version

- **WHEN** a version is `latest`
- **THEN** the call fails with `InvalidInput` naming that version
