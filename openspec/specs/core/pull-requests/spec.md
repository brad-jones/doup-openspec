# core/pull-requests Specification

## Purpose

Defines what doup puts in the pull requests & commits it makes: the title & commit message, the body with its release
notes & size limit, the comment left on closing, & the fingerprint that records what built each pull request.

## Requirements

### Requirement: Title & commit message

An update's commit message & its pull request's title SHALL both be `chore(doup): update <name> from <current> to
<version>`, where `<current>` is the dependency's current version & `<version>` the update's.

#### Scenario: Title

- **WHEN** `serde` is updated from `1.2.3` to `1.4.0`
- **THEN** the commit message & the pull request's title are `chore(doup): update serde from 1.2.3 to 1.4.0`

### Requirement: The body describes the update

A pull request's body SHALL be markdown with: a summary of the update; for a `latest` update, a warning that it may hold
breaking changes; a note pointing at the dependency's other update, when it has one, linking to its pull request when
that exists; a table of the dependency, its plugin, registry & versions; a table of every manifest & lock file it occurs
in; its release notes; & a footer saying how doup manages the pull request.

#### Scenario: Latest update

- **GIVEN** `serde` with a `next` update to `1.4.0` & a `latest` update to `2.0.0`
- **WHEN** the `latest` pull request's body is built
- **THEN** it warns of breaking changes, points at the `1.4.0` update, & has the dependency & occurrence tables

### Requirement: Paired pull requests link to each other

When a dependency has both a `next` & a `latest` update, each one's pull request body SHALL link to the other's pull
request. The link SHALL be added once both exist, & kept right on later runs: a pull request whose link is out of date,
because the other was created, recreated, or is gone (merged or closed), SHALL be rebuilt, saying why. The pull request
a body links to SHALL be recorded in its fingerprint, & SHALL NOT count as a change of doup.

#### Scenario: Both created

- **GIVEN** `serde` with a `next` & a `latest` update & no open pull request
- **WHEN** both pull requests are created
- **THEN** each body links to the other's pull request

#### Scenario: Other merged

- **GIVEN** open `next` & `latest` pull requests that link to each other
- **WHEN** the `next` one is merged & so `serde` has no `next` update
- **THEN** the `latest` pull request is rebuilt without a link, saying that its other pull request changed

### Requirement: Values are shown safely

Every value a plugin gave that the body shows, eg: a dependency's name, a version or a path, SHALL be shown so that it
can't break the markdown it is in, eg: a table, or inject markup.

#### Scenario: Pipe in a name

- **GIVEN** a dependency whose name contains `|` & a backtick
- **WHEN** its pull request's body is built
- **THEN** its tables still render with the same columns, & the name is shown as written

### Requirement: Release notes are fetched once per dependency

A dependency's release notes SHALL be fetched once, up to its newest update's version, & shared by its updates. Each
pull request SHALL only show the notes of versions up to its own, newest first. Notes whose version, or the update's,
can't be read as a version SHALL be kept, after the rest, in the order given. A version SHALL be read leniently: a
leading `v` is ignored & a missing minor or patch is `0`.

#### Scenario: Shared notes

- **GIVEN** `serde` at `1.2.3` with updates to `1.4.0` & `2.0.0`, & notes for `1.3.0`, `1.4.0` & `2.0.0`
- **WHEN** both pull requests are built
- **THEN** the notes are fetched once, the `1.4.0` pull request shows `1.4.0` then `1.3.0`, & the `2.0.0` one shows all
  three, newest first

#### Scenario: Lenient versions

- **GIVEN** notes for `v1.3` & `nightly`, & an update to `1.4.0`
- **WHEN** the body is built
- **THEN** `v1.3` is shown as `1.3.0`'s notes & `nightly` is kept after it

### Requirement: Release notes are collapsible

Each release note SHALL be shown in a collapsible section headed by its version & linking to its URL, with only the
newest open.

#### Scenario: Two notes

- **WHEN** a body shows notes for `1.4.0` & `1.3.0`
- **THEN** `1.4.0`'s section is open & `1.3.0`'s is collapsed, & each links to its URL

### Requirement: The body fits a size limit

A body SHALL be at most 60,000 bytes. When the notes don't fit, the oldest notes SHALL become links to their URLs, & any
that still don't fit SHALL be counted in one line saying how many were left out.

#### Scenario: Too many notes

- **GIVEN** an update with 500 long release notes
- **WHEN** its body is built
- **THEN** it is at most 60,000 bytes, the newest notes are shown in full, older ones as links, & the rest counted

### Requirement: Missing release notes never fail a pull request

When a dependency's release notes can't be fetched, its pull requests SHALL still be created or updated, their bodies
saying the release notes couldn't be fetched, & a warning SHALL be logged.

#### Scenario: Notes unavailable

- **GIVEN** an ecosystem plugin whose release notes lookup fails
- **WHEN** an update is created
- **THEN** its pull request is opened, saying the release notes couldn't be fetched

### Requirement: Rebuilt pull requests say why

When an open pull request is updated, its body SHALL say why it was rebuilt, eg: a newer version, doup changing (& what
changed), or the default branch moving on.

#### Scenario: Rebuilt for a new version

- **WHEN** an open pull request at `1.3.0` is updated to `1.4.0`
- **THEN** its body notes that it was rebuilt for a newer version

### Requirement: Closing explains itself

When doup closes a pull request it SHALL post a comment holding the reason it is being closed.

#### Scenario: Close comment

- **WHEN** a pull request is closed because its dependency is no longer used
- **THEN** a comment saying so is posted on it as it is closed

### Requirement: Every pull request records a fingerprint

Every pull request doup creates or updates SHALL record a fingerprint of what built it: the host's revision; the start
of the platform plugin's image digest & a short hash of its `with`; & the same for the ecosystem plugin that made the
update. A fingerprint SHALL never be empty nor hold whitespace.

#### Scenario: Fingerprint parts

- **WHEN** a pull request is created
- **THEN** its fingerprint names the host revision, the platform's & the ecosystem's images & their `with` hashes

### Requirement: The fingerprint ignores secrets & env

A plugin's `with` hash SHALL be of its `with` as written in the config file, the shared `with` merged in, with
`${env:...}` & `${secret:...}` references unresolved & env overrides ignored. Only a change to its keys or values SHALL
change it, never their order. So rotating a secret or changing an env var SHALL never rebuild a pull request.

#### Scenario: Rotated secret

- **GIVEN** an open pull request built with `github_token: ${secret:github_token}`
- **WHEN** the secret's value changes & the repo is updated again
- **THEN** the fingerprint matches & the pull request isn't rebuilt

#### Scenario: Reordered keys

- **WHEN** a plugin's `with` keys are reordered in the config file
- **THEN** its `with` hash doesn't change

### Requirement: Fingerprints are compared leniently

Comparing a recorded fingerprint with the current one SHALL list what changed: the host, a plugin's image or a plugin's
`with`. Parts it doesn't know SHALL be ignored & a missing part SHALL count as changed. A fingerprint with none of the
known parts, eg: an empty one, SHALL count as unrecorded, which differs from every fingerprint.

#### Scenario: Unknown part

- **GIVEN** a recorded fingerprint with every current part plus an unknown `extra=1`
- **WHEN** it is compared
- **THEN** nothing changed

#### Scenario: Empty fingerprint

- **GIVEN** an open pull request on a doup branch with an empty fingerprint
- **WHEN** it is compared
- **THEN** it counts as unrecorded, & the pull request is rebuilt
