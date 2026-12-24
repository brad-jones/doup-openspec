# Spec Delta

## MODIFIED Requirements

### Requirement: Title & commit message

An update's commit message & its pull request's title SHALL both be `chore(doup): update <name> from <current> to
<version>`, where `<current>` is the dependency's current version & `<version>` the update's.

#### Scenario: Title

- **WHEN** `serde` is updated from `1.2.3` to `1.4.0`
- **THEN** the commit message & the pull request's title are `chore(doup): update serde from 1.2.3 to 1.4.0`

#### Scenario: Grouped title

- **WHEN** group `golang-x`'s `next` & `latest` grouped updates are built
- **THEN** their titles are `chore(doup): update group golang-x` & `chore(doup): update group golang-x (latest)`

### Requirement: The body fits a size limit

A body SHALL be at most 60,000 bytes. When the notes don't fit, the oldest notes SHALL become links to their URLs, & any
that still don't fit SHALL be counted in one line saying how many were left out. In a grouped pull request, each
dependency's notes SHALL be cut down this way within an equal share of the room left, a dependency that needs less
passing what it leaves on to the dependencies after it.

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

### Requirement: Grouped pull requests share release notes

A dependency's release notes SHALL be fetched once whether its updates are proposed on their own, in groups, or both, up
to its newest update's version, & each pull request SHALL show only the notes of versions up to its own update of the
dependency.

#### Scenario: Next grouped, latest alone

- **GIVEN** `serde` at `1.2.3` with a `next` update to `1.4.0` in a group & a `latest` update to `2.0.0` on its own
- **WHEN** both pull requests are built
- **THEN** `serde`'s notes are fetched once, up to `2.0.0`, the grouped pull request shows them up to `1.4.0`, & the
  other up to `2.0.0`

### Requirement: A group's pull requests link to each other

When a group has both a `next` & a `latest` grouped update, each one's pull request body SHALL link to the other's, &
the link SHALL be added, kept right & recorded in the fingerprint exactly as for a dependency's paired pull requests.

#### Scenario: Group's pair

- **GIVEN** group `golang-x` with a `next` & a `latest` grouped update & no open pull request
- **WHEN** both grouped pull requests are created
- **THEN** each body links to the other's pull request

#### Scenario: Group's other merged

- **GIVEN** open `next` & `latest` grouped pull requests of `golang-x` that link to each other
- **WHEN** the `next` one is merged & so `golang-x` has no `next` grouped update
- **THEN** the `latest` grouped pull request is rebuilt without a link, saying that its other pull request changed
