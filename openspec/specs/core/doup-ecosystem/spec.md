# core/doup-ecosystem Specification

## Purpose

Defines the `doup` ecosystem doup adds to every repo by itself, so that a repo's doup config & lock file are kept up to
date without anyone naming the plugin that does it.

## Requirements

### Requirement: Every repo has a doup ecosystem

When doup runs as a release, it SHALL add an ecosystem plugin with `use` `doup:<version>`, doup's own version, to the
ecosystems the repo config lists, whenever it loads, locks or upgrades that repo's plugins. It SHALL be added after the
listed ecosystems & SHALL get the repo config's shared `with`, as they do. It SHALL NOT be added to the repo config
file, & SHALL NOT count towards its at least one ecosystem. A development build, whose version isn't a release, SHALL
add nothing.

#### Scenario: Not listed

- **GIVEN** doup `0.2.0` & a repo config whose only ecosystem is `go@^0.1`
- **WHEN** the repo is updated
- **THEN** its ecosystems are `go` & `doup`, & `doup` runs the image `ecosystem-doup` of tag `0.2.0`

#### Scenario: Shared settings

- **GIVEN** a repo config with a shared `with: {github_token: ${secret:github_token}}`
- **WHEN** the `doup` ecosystem is loaded
- **THEN** it is configured with that token, as the listed ecosystems are

#### Scenario: A development build

- **GIVEN** doup `0.0.0-dev`
- **WHEN** a repo is updated, locked or upgraded
- **THEN** its plugins are exactly those the repo config lists

#### Scenario: Never written

- **GIVEN** doup `0.2.0`
- **WHEN** `doup upgrade --latest` raises a range in `doup.yaml`
- **THEN** `doup.yaml` has no `doup` ecosystem

### Requirement: A repo's own doup ecosystem wins

When the repo config names an ecosystem `doup`, by its `use` or its `id`, doup SHALL add nothing, & that plugin SHALL be
the one that runs, pinned & configured as written.

#### Scenario: Named by id

- **GIVEN** doup `0.2.0` & an ecosystem `id: doup` whose `use` is `./plugins/mine.ts`
- **WHEN** the repo is updated
- **THEN** doup adds no ecosystem

#### Scenario: Explicit

- **GIVEN** doup `0.2.0` & an ecosystem `use: doup@^0.2` with `network` rules
- **WHEN** the repo is updated
- **THEN** there is one `doup` ecosystem, the listed one, with those rules

#### Scenario: Added by name

- **GIVEN** doup `0.2.0`, a `doup.lock` with an entry for `ecosystem-doup` at `0.2.0`, & `ecosystem-doup`'s highest
  release `0.2.0`
- **WHEN** `doup` is added
- **THEN** the repo config lists `doup@^0.2.0`, `doup.lock` has its `^0.2.0` entry & not the `0.2.0` one, & there is one
  `doup` ecosystem

#### Scenario: Removed by name

- **GIVEN** doup `0.2.0`, ecosystems `go@^0.1` & `doup@^0.2`, & a `doup.lock` locking both
- **WHEN** `doup` is removed
- **THEN** the repo config no longer lists `doup`, & `doup.lock` has an entry for `ecosystem-doup` at `0.2.0` instead of
  the `doup@^0.2` one

### Requirement: It is locked like any other plugin

Locking & upgrading SHALL include the implicit ecosystem: it is locked to the digest of its tag, kept while doup's
version stays the same, re-resolved by an upgrade, & never pruned as unused. When it can't be loaded, eg: without a lock
entry, the run SHALL skip it with a warning naming `doup` & saying why, only when it isn't locked or its container can't
be started from its image, & carry on with the repo's other ecosystems, unlike a plugin the config lists, whose failure
fails the repo.

#### Scenario: Locked

- **GIVEN** doup `0.2.0` & a repo with no `doup.lock`
- **WHEN** the plugins are locked
- **THEN** `doup.lock` has the plugins of the config & an entry for `ecosystem-doup` at tag `0.2.0`

#### Scenario: Kept

- **GIVEN** a `doup.lock` with an entry for `ecosystem-doup` at `0.2.0`, & doup `0.2.0`
- **WHEN** the plugins are locked again
- **THEN** that entry is kept, without reaching the registry

#### Scenario: A new doup

- **GIVEN** a `doup.lock` with an entry for `ecosystem-doup` at `0.1.5`, & doup `0.2.0`
- **WHEN** an update starts
- **THEN** the listed ecosystems are updated, & a warning says `doup` isn't locked & to run `doup lock`

#### Scenario: Locking a new doup

- **GIVEN** a `doup.lock` with an entry for `ecosystem-doup` at `0.1.5`, & doup `0.2.0`
- **WHEN** the plugins are locked
- **THEN** the entry for `0.2.0` is added & the one for `0.1.5` removed

#### Scenario: Set up

- **GIVEN** doup `0.2.0` & a repo with no `doup.lock`
- **WHEN** it is set up
- **THEN** `doup.lock` has an entry for `ecosystem-doup` at tag `0.2.0`, with no requirement

#### Scenario: Another plugin added or removed

- **GIVEN** doup `0.2.0`, ecosystems `go@^0.1` & `bun@^0.1`, & a `doup.lock` locking them & `ecosystem-doup` at `0.2.0`
- **WHEN** `npm` is added, or `bun` is removed
- **THEN** the `ecosystem-doup` entry is kept as it was, without reaching its registry

#### Scenario: Removed by name when not listed

- **GIVEN** doup `0.2.0`, a repo config that lists no `doup` ecosystem, & a `doup.lock` with an entry for
  `ecosystem-doup` at `0.2.0`
- **WHEN** `doup` is removed
- **THEN** `doup` is reported as not present, & neither `doup.yaml` nor `doup.lock` is changed

#### Scenario: Upgraded

- **GIVEN** doup `0.2.0`, & a `doup.lock` with an entry for `ecosystem-doup` at `0.2.0` whose tag has since moved to
  another digest
- **WHEN** `doup lock --upgrade` is run
- **THEN** the entry is locked to `0.2.0` at the new digest & reported upgraded, & nothing is reported removed

#### Scenario: Upgraded from an older doup

- **GIVEN** doup `0.2.0` & a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`
- **WHEN** `doup lock --upgrade` is run
- **THEN** an entry for `0.2.0` is added & reported added, & the `0.1.6` entry is removed & reported removed

### Requirement: A development build keeps the implicit ecosystem's lock entries

When doup isn't a release & no ecosystem the repo config lists is named `doup`, by its `use` or its `id`, every command
that locks (lock, lock with an upgrade, add, remove & upgrade) SHALL leave each entry of `doup.lock` for the implicit
ecosystem's image with an exact tag as it is: never removed, never re-resolved, even by an upgrade of every plugin, &
reported neither as a locked plugin nor as removed. It SHALL still lock no entry of its own.

#### Scenario: Locked by a development build

- **GIVEN** doup `0.0.0-dev` & a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`
- **WHEN** `doup lock` is run
- **THEN** that entry is still in `doup.lock`, unchanged, & isn't reported as removed

#### Scenario: Several entries kept by a development build

- **GIVEN** doup `0.0.0-dev` & a `doup.lock` with entries for `ecosystem-doup` at `0.1.5` & at `0.1.6`
- **WHEN** `doup lock` is run
- **THEN** both entries are still in `doup.lock`, & nothing is reported removed

#### Scenario: Upgraded by a development build

- **GIVEN** doup `0.0.0-dev`, a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`, & newer tags of the listed
  plugins
- **WHEN** `doup lock --upgrade` is run
- **THEN** the listed plugins are upgraded, the `ecosystem-doup` entry is unchanged, no registry is asked about
  `ecosystem-doup`, & the report has no `doup` plugin & nothing removed

#### Scenario: Added or removed by a development build

- **GIVEN** doup `0.0.0-dev`, ecosystems `go@^0.1` & `bun@^0.1`, & a `doup.lock` with an entry for `ecosystem-doup` at
  `0.1.6`
- **WHEN** `npm` is added, or `bun` is removed
- **THEN** the `ecosystem-doup` entry is still in `doup.lock`, unchanged

#### Scenario: Removed by name in a development build

- **GIVEN** doup `0.0.0-dev`, a repo config that lists no `doup` ecosystem, & a `doup.lock` with an entry for
  `ecosystem-doup` at `0.1.6`
- **WHEN** `doup` is removed
- **THEN** `doup` is reported as not present, & neither `doup.yaml` nor `doup.lock` is changed

#### Scenario: Upgrading doup by name in a development build

- **GIVEN** doup `0.0.0-dev` & a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`
- **WHEN** `doup lock --upgrade doup` is run
- **THEN** it fails naming `doup`, nothing is resolved, & `doup.lock` is unchanged

#### Scenario: Raised by a development build

- **GIVEN** doup `0.0.0-dev`, a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`, & a listed range a newer
  release is outside of
- **WHEN** `doup self-update --latest` upgrades the plugins
- **THEN** the range is raised in the repo config, & the `ecosystem-doup` entry is unchanged

#### Scenario: A range entry in a development build

- **GIVEN** doup `0.0.0-dev`, a repo config that lists no `doup` ecosystem, & a `doup.lock` with an entry for
  `ecosystem-doup` with the requirement `^0.1`
- **WHEN** `doup lock` is run
- **THEN** that entry is removed & reported removed, as the implicit ecosystem never has a range

#### Scenario: Listed in a development build

- **GIVEN** doup `0.0.0-dev`, an ecosystem `use: doup@^0.2` (or one with `id: doup`), & a `doup.lock` with an entry for
  `ecosystem-doup` at `0.1.6`
- **WHEN** `doup lock` is run
- **THEN** the `0.1.6` entry is removed & reported removed, as a listed `doup` wins

### Requirement: Its dependencies are updated like any other

The implicit ecosystem SHALL discover the repo's plugins as dependencies, & its updates SHALL become pull requests like
any ecosystem's, with release notes where its notes plugin finds them, keyed by its name `doup`.

#### Scenario: A pull request

- **GIVEN** doup `0.2.0`, `use: go@^0.1` locked to `0.1.3` & a newer `0.1.5`
- **WHEN** the repo is updated
- **THEN** a pull request for the `doup` ecosystem's update of that image to `0.1.5`, changing `doup.lock`, is opened
