# core/pull-requests Specification

## Purpose

Defines what doup puts in the pull requests & commits it makes: the title & commit message, the body with its release
notes & size limit, the comment left on closing, & the fingerprint that records what built each pull request.

## Requirements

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

### Requirement: Release notes are collapsible

Each release note SHALL be shown in a collapsible section headed by its version & linking to its URL, with only the
newest open.

#### Scenario: Two notes

- **WHEN** a body shows notes for `1.4.0` & `1.3.0`
- **THEN** `1.4.0`'s section is open & `1.3.0`'s is collapsed, & each links to its URL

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
of the platform plugin's digest (its image's, or for a script the digest `host/script-plugins` defines) & a short hash
of its `with`; & the same for the ecosystem plugin that made the update, or, for a grouped update, for every ecosystem
plugin with an update in it. A fingerprint SHALL never be empty nor hold whitespace.

#### Scenario: Fingerprint parts

- **WHEN** a pull request is created
- **THEN** its fingerprint names the host revision, the platform's & the ecosystem's images & their `with` hashes

#### Scenario: One of a group's plugins changed

- **GIVEN** an open grouped pull request holding updates from `go` & `bun`
- **WHEN** `bun`'s image changes & the repo is updated again
- **THEN** the pull request is rebuilt, saying an ecosystem plugin changed

#### Scenario: Script ecosystem

- **GIVEN** an ecosystem with `use: ./.doup/ecosystems/apm.ts`
- **WHEN** it makes a pull request
- **THEN** the fingerprint holds the start of the script's digest & its `with` hash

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

### Requirement: Release notes never mention or link back

Release notes shown in a body SHALL NOT notify any user or leave a back link on an upstream repository. Outside code,
`@user` & `@org/team` mentions & `#123`, `owner/repo#123` or `GH-123` references SHALL be shown as written but broken so
GitHub does not act on them, & GitHub issue, pull request & discussion addresses SHALL point at `redirect.github.com`.
Code, as GitHub acts on nothing in it, & every other link address SHALL be left as written.

#### Scenario: Mentions

- **GIVEN** a release note saying `Thanks @someone`
- **WHEN** a body is built
- **THEN** it shows `@someone` but doesn't mention the user

#### Scenario: References

- **GIVEN** a release note saying `Fixes #12 & https://github.com/o/r/pull/5`
- **WHEN** a body is built
- **THEN** neither the reference nor the address links back to the upstream repository, & the address still links to the
  pull request via `redirect.github.com`

#### Scenario: Code is left as written

- **GIVEN** a release note with a fenced code block holding `npm i @types/node`
- **WHEN** a body is built
- **THEN** the command is shown byte for byte as written

#### Scenario: Link addresses are left as written

- **GIVEN** a release note linking `[docs](https://example.com/?user=@a#123)`
- **WHEN** a body is built
- **THEN** the link's address is unchanged

### Requirement: Each release note is self contained

What a release note leaves open, eg: a code fence or an HTML element, SHALL end with the note, & SHALL NOT change how
the rest of the body is shown. A note SHALL NOT be able to hide anything in the body, so its comments are left out, & a
note of which nothing is left to show SHALL be shown as having no notes.

#### Scenario: Unclosed fence

- **GIVEN** notes for `2.0.0` ending inside an unclosed fence, & notes for `1.0.0` with a code block & `Thanks @b`
- **WHEN** a body is built
- **THEN** both sections are shown, & `1.0.0`'s code is code & its mention is broken

#### Scenario: Only a comment

- **GIVEN** a release note that is only `<!-- doup:version=9.9.9 -->`
- **WHEN** a body is built
- **THEN** the note is shown as having no notes, & the comment isn't in the body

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
