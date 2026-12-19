# config/plugin-references Specification

## Purpose

Defines how a plugin's `use` is read. It can be an OCI image (optionally with a tag, digest or npm-style version range),
a short name for an official plugin, or a local script, so every part of doup agrees on what a reference means.

## Requirements

### Requirement: Kinds of plugin reference

A `use` SHALL be exactly one of:

- a local script path, if it starts with `./` or `../`;
- a short name for an official plugin, if its name has no `/`;
- an OCI image reference otherwise.

Anything that is none of these SHALL fail, & the error SHALL name the reference & why it is invalid.

#### Scenario: Script path

- **WHEN** `use` is `./.doup/ecosystems/apm.ts`
- **THEN** it is a script plugin

#### Scenario: Image reference

- **WHEN** `use` is `ghcr.io/acme/doup-npm`
- **THEN** it is an image plugin for `ghcr.io/acme/doup-npm`

#### Scenario: Garbage

- **WHEN** `use` is `Not An Image!`
- **THEN** loading fails with an error naming `Not An Image!`

### Requirement: Short names for official plugins

A short name SHALL expand to an official plugin's image, `ghcr.io/brad-jones/doup-openspec/<role>-<name>`. `<role>` is
`platform` for the platform plugin, `ecosystem` for an ecosystem plugin & `notes` for a notes plugin an ecosystem
declares. A short name MAY take a tag, digest or range like any image. An image hosted under that namespace SHALL also
count as official.

#### Scenario: Ecosystem short name

- **WHEN** an ecosystem's `use` is `bun`
- **THEN** its image is `ghcr.io/brad-jones/doup-openspec/ecosystem-bun:latest`

#### Scenario: Platform short name with range

- **WHEN** the platform's `use` is `github@^1`
- **THEN** its image is `ghcr.io/brad-jones/doup-openspec/platform-github` with the range `^1`

#### Scenario: Notes short name with digest

- **WHEN** an ecosystem's image declares the notes plugin `github@sha256:<64 hex>`
- **THEN** its image is `ghcr.io/brad-jones/doup-openspec/notes-github` pinned to that digest

### Requirement: Exact tags use `:`

A `:` after the image name SHALL always mean a literal OCI tag, never a version range. The tag SHALL match the OCI tag
grammar (`[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}`). An image with no tag, digest or range SHALL mean `:latest`. A `:`
followed by a `/` is a registry port, not a tag.

#### Scenario: Exact tag

- **WHEN** `use` is `ghcr.io/acme/foo:1.2.3`
- **THEN** it is the exact tag `1.2.3`, which a lock pins to a digest

#### Scenario: Range after a colon is rejected

- **WHEN** `use` is `ghcr.io/acme/foo:^1.2.3`
- **THEN** loading fails, saying `^1.2.3` is not a valid tag & that a version range must follow `@`

#### Scenario: Registry port

- **WHEN** `use` is `localhost:5000/foo`
- **THEN** it is image `localhost:5000/foo` with tag `latest`

### Requirement: Digests pin an image

An `@` followed by a digest (`sha256:` & 64 hex chars, or `sha512:` & 128 hex chars) SHALL pin the image to that digest.
It MAY follow a tag. A reference pinned to a digest SHALL NOT need a lock entry.

#### Scenario: Tag & digest

- **WHEN** `use` is `ghcr.io/acme/foo:1.2.3@sha256:<64 hex>`
- **THEN** the image is pinned to that digest, & the tag is kept for display

### Requirement: Version ranges use `@`

An `@` followed by anything other than a digest SHALL be read as a version:

- an exact semver version (eg: `@1.2.3`) means the tag `1.2.3`;
- an npm-style semver range (eg: `@^1.2`, `@~1.2.3`, `@1.x`, `@>=1 <2`) is resolved to a tag by the lock;
- any other valid OCI tag (eg: `@latest`) means that tag.

A `use` SHALL NOT have both a `:` tag & a range, nor more than one `@`.

#### Scenario: Range

- **WHEN** `use` is `ghcr.io/acme/foo@^1.2.3`
- **THEN** it is a range `^1.2.3` on `ghcr.io/acme/foo`, which must be locked before it can run

#### Scenario: Exact version after @

- **WHEN** `use` is `foo/bar@1.2.3`
- **THEN** it is the same as `foo/bar:1.2.3`

#### Scenario: Tag & range

- **WHEN** `use` is `foo/bar:1.0@^1`
- **THEN** loading fails, saying the reference has both a tag & a version

### Requirement: Ranges follow npm semantics

A version range SHALL be matched the way npm matches ranges. A bare version is exact. A pre-release only matches when
the range itself names a pre-release of the same major, minor & patch.

#### Scenario: Caret on 0.x

- **WHEN** the range is `^0.1.2`
- **THEN** `0.1.9` matches & `0.2.0` does not

#### Scenario: Pre-release excluded

- **WHEN** the range is `^1.2.0`
- **THEN** `1.3.0-beta.1` does not match

### Requirement: Choosing a tag for a range

Given the tags of an image, a range SHALL pick the highest tag that is an exact semver version in the range. Tags that
aren't exact versions (eg: `latest` or `v1.2.3`) SHALL be ignored. When no tag matches, no tag SHALL be picked.

#### Scenario: Highest matching tag

- **WHEN** the range is `^1.2` & the tags are `1.2.0`, `1.4.1`, `2.0.0`, `latest` & `v1.9.0`
- **THEN** `1.4.1` is picked

#### Scenario: No match

- **WHEN** the range is `^3` & the tags are `1.0.0` & `2.0.0`
- **THEN** no tag is picked

### Requirement: Script plugins

A script path SHALL be relative to the directory of the repo config. It SHALL resolve, after following symlinks, to an
existing regular file inside the repository. Its extension SHALL pick its language: `.ts`, `.mts`, `.js` & `.mjs` are
TypeScript/JavaScript, & `.py` is Python. Any other extension SHALL be rejected. A script plugin SHALL NOT be locked.

#### Scenario: Python script

- **WHEN** `use` is `./.doup/ecosystems/custom.py` & that file exists
- **THEN** it is a Python script plugin

#### Scenario: Escaping the repository

- **WHEN** `use` is `../../etc/passwd.py`, or a symlink in the repo points outside it
- **THEN** loading fails, saying the script must be inside the repository

#### Scenario: Unsupported language

- **WHEN** `use` is `./plugin.rb`
- **THEN** loading fails, saying `.rb` scripts are not supported

#### Scenario: Missing script

- **WHEN** `use` is `./.doup/missing.ts` & that file doesn't exist
- **THEN** loading fails with an error naming the path
