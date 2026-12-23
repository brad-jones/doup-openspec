# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
