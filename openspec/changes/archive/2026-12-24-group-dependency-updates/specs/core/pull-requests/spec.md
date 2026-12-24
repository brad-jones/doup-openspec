# Spec Delta

## MODIFIED Requirements

### Requirement: Title & commit message

An update's commit message & its pull request's title SHALL both be `chore(doup): update <name> from <current> to
<version>`, where `<current>` is the dependency's current version & `<version>` the update's. A grouped update's title
SHALL be `chore(doup): update group <group>`, with ` (latest)` added for a `latest` one, & its commit message SHALL be
as a grouped commit lists its updates.

#### Scenario: Title

- **WHEN** `serde` is updated from `1.2.3` to `1.4.0`
- **THEN** the commit message & the pull request's title are `chore(doup): update serde from 1.2.3 to 1.4.0`

#### Scenario: Grouped title

- **WHEN** group `golang-x`'s `next` & `latest` grouped updates are built
- **THEN** their titles are `chore(doup): update group golang-x` & `chore(doup): update group golang-x (latest)`

### Requirement: The body describes the update

An ungrouped update's pull request body SHALL be markdown with: a summary of the update; for a `latest` update, a
warning that it may hold breaking changes; a note pointing at the dependency's other update, when it has one, linking to
its pull request when that exists, even when that update is grouped; a table of the dependency, its plugin, registry &
versions; a table of every manifest & lock file it occurs in; its release notes; & a footer saying how doup manages the
pull request.

#### Scenario: Latest update

- **GIVEN** `serde` with a `next` update to `1.4.0` & a `latest` update to `2.0.0`
- **WHEN** the `latest` pull request's body is built
- **THEN** it warns of breaking changes, points at the `1.4.0` update, & has the dependency & occurrence tables

#### Scenario: Latest alone, next grouped

- **GIVEN** `serde` with a `next` update to `1.4.0` in group `rust`, whose grouped pull request is open, & a `latest`
  update to `2.0.0` on its own
- **WHEN** the `latest` pull request's body is built
- **THEN** it points at the `1.4.0` update & links to group `rust`'s `next` grouped pull request, & that link is kept
  right on later runs as a pair's is

### Requirement: The body fits a size limit

A body SHALL be at most 60,000 bytes. When the notes don't fit, the oldest notes SHALL become links to their URLs, & any
that still don't fit SHALL be counted in one line saying how many were left out. In a grouped pull request, each
dependency's notes SHALL be cut down this way within an equal share of the room left, a dependency that needs less
passing what it leaves on to the others.

#### Scenario: Too many notes

- **GIVEN** an update with 500 long release notes
- **WHEN** its body is built
- **THEN** it is at most 60,000 bytes, the newest notes are shown in full, older ones as links, & the rest counted

#### Scenario: Grouped notes

- **GIVEN** a grouped update of 3 dependencies, the first with 500 long release notes & the others with one short note
  each
- **WHEN** its body is built
- **THEN** it is at most 60,000 bytes, & every dependency's newest note is shown in full

### Requirement: Every pull request records a fingerprint

Every pull request doup creates or updates SHALL record a fingerprint of what built it: the host's revision; the start
of the platform plugin's image digest & a short hash of its `with`; & the same for the ecosystem plugin that made the
update, or, for a grouped update, for every ecosystem plugin with an update in it. A fingerprint SHALL never be empty
nor hold whitespace.

#### Scenario: Fingerprint parts

- **WHEN** a pull request is created
- **THEN** its fingerprint names the host revision, the platform's & the ecosystem's images & their `with` hashes

#### Scenario: One of a group's plugins changed

- **GIVEN** an open grouped pull request holding updates from `go` & `bun`
- **WHEN** `bun`'s image changes & the repo is updated again
- **THEN** the pull request is rebuilt, saying an ecosystem plugin changed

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

#### Scenario: Next grouped, latest alone

- **GIVEN** `serde` at `1.2.3` with a `next` update to `1.4.0` in a group & a `latest` update to `2.0.0` on its own
- **WHEN** both pull requests are built
- **THEN** `serde`'s notes are fetched once, up to `2.0.0`, the grouped pull request shows them up to `1.4.0`, & the
  other up to `2.0.0`

## ADDED Requirements

### Requirement: A grouped commit lists its updates

A grouped update's commit message SHALL be its title, then a blank line, then a line `update <name> from <current> to
<version>` for each of its updates, in dependency order.

#### Scenario: Grouped commit

- **WHEN** group `golang-x`'s `next` grouped update holds `golang.org/x/net` from `v0.29.0` to `v0.30.0` &
  `golang.org/x/text` from `v0.19.0` to `v0.20.0`
- **THEN** its commit message is `chore(doup): update group golang-x`, a blank line, `update golang.org/x/net from
  v0.29.0 to v0.30.0` & `update golang.org/x/text from v0.19.0 to v0.20.0`

### Requirement: A grouped body describes every update in it

A grouped pull request's body SHALL be markdown with: a summary naming the group & how many updates it holds; for a
`latest` grouped update, a warning that it may hold breaking changes; a note pointing at the group's other grouped
update, when it has one; a table of every update, with its dependency, plugin, registry & versions; a table of every
manifest & lock file each dependency occurs in; each dependency's release notes, headed by its name; & the footer.

#### Scenario: Grouped body

- **GIVEN** group `golang-x`'s `latest` grouped update holding `golang.org/x/net` & `golang.org/x/text`, & a `next`
  grouped update with an open pull request
- **WHEN** its body is built
- **THEN** it names `golang-x` & 2 updates, warns of breaking changes, links to the `next` pull request, lists both
  updates & where each is used, & has a release notes section for each dependency

#### Scenario: A member's notes couldn't be fetched

- **GIVEN** a grouped update of `golang.org/x/net` & `golang.org/x/text`, & a release notes lookup of `golang.org/x/net`
  that fails
- **WHEN** its pull request is built
- **THEN** it is created, `golang.org/x/net`'s section says its release notes couldn't be fetched, &
  `golang.org/x/text`'s notes are shown

#### Scenario: A member without notes

- **GIVEN** a grouped update whose `golang.org/x/text` has no release notes
- **WHEN** its body is built
- **THEN** `golang.org/x/text`'s section says no release notes were found, & the other members' notes are shown

### Requirement: A group's pull requests link to each other

When a group has both a `next` & a `latest` grouped update, each one's pull request body SHALL link to the other's, &
the link SHALL be added once both exist, kept right on later runs, rebuilt when it is out of date & recorded in the
fingerprint, exactly as for a dependency's paired pull requests. So SHALL a lone update's link to the grouped pull
request its dependency's other update is in.

#### Scenario: Group's pair

- **GIVEN** group `golang-x` with a `next` & a `latest` grouped update & no open pull request
- **WHEN** both grouped pull requests are created
- **THEN** each body links to the other's pull request

#### Scenario: Group's other merged

- **GIVEN** open `next` & `latest` grouped pull requests of `golang-x` that link to each other
- **WHEN** the `next` one is merged & so `golang-x` has no `next` grouped update
- **THEN** the `latest` grouped pull request is rebuilt without a link, saying that its other pull request changed

#### Scenario: Lone update's group recreated

- **GIVEN** `serde`'s lone `latest` pull request linking to group `rust`'s `next` grouped pull request
- **WHEN** that grouped pull request is closed & a new one is opened for `rust`'s `next` updates
- **THEN** the `latest` pull request is rebuilt to link to the new one, saying that its other pull request changed

### Requirement: A grouped footer says how to decline the group

A grouped pull request's footer SHALL say that closing it declines this set of updates, & that doup proposes the group
again once any of them changes.

#### Scenario: Grouped footer

- **WHEN** a grouped pull request's body is built
- **THEN** its footer says closing it declines this set of updates, until one of them changes

### Requirement: A grouped body too large lists what fits

When a grouped body's head doesn't fit the size limit once its occurrences are cut, its table of updates SHALL list as
many updates as fit, then say how many more it holds, & release notes SHALL only be shown for the updates listed, so the
body still fits.

#### Scenario: Group too large

- **GIVEN** a grouped update of 1,000 dependencies, each with a long name
- **WHEN** its body is built
- **THEN** it is at most 60,000 bytes, lists the first updates in dependency order, & says how many more the group holds

#### Scenario: Many members with many notes

- **GIVEN** a grouped update of 500 dependencies with short names, each with 500 release notes
- **WHEN** its body is built
- **THEN** it is at most 60,000 bytes
