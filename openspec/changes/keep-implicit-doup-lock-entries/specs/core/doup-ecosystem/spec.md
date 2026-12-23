# Spec Delta

## ADDED Requirements

### Requirement: A development build keeps its lock entries

When doup isn't a release & no ecosystem the repo config lists is named `doup`, every command that locks (lock, lock
with an upgrade, add, remove & upgrade) SHALL leave each entry of `doup.lock` for the implicit ecosystem's image with an
exact tag as it is: never removed, never re-resolved, even by an upgrade of every plugin, & reported neither as a locked
plugin nor as removed. It SHALL still lock no entry of its own.

#### Scenario: Locked by a development build

- **GIVEN** doup `0.0.0-dev` & a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`
- **WHEN** the plugins are locked
- **THEN** that entry is still in `doup.lock`, unchanged, & isn't reported as removed

#### Scenario: Upgraded by a development build

- **GIVEN** doup `0.0.0-dev`, a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`, & newer tags of the listed
  plugins
- **WHEN** every plugin is upgraded
- **THEN** the listed plugins are upgraded, the `ecosystem-doup` entry is unchanged, no registry is asked about
  `ecosystem-doup`, & the report has no `doup` plugin & nothing removed

#### Scenario: Added or removed by a development build

- **GIVEN** doup `0.0.0-dev`, ecosystems `go@^0.1` & `bun@^0.1`, & a `doup.lock` with an entry for `ecosystem-doup` at
  `0.1.6`
- **WHEN** `npm` is added, or `bun` is removed
- **THEN** the `ecosystem-doup` entry is still in `doup.lock`, unchanged

#### Scenario: Raised by a development build

- **GIVEN** doup `0.0.0-dev`, a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`, & a listed range a newer
  release is outside of
- **WHEN** the plugins are upgraded to their latest releases
- **THEN** the range is raised in the repo config, & the `ecosystem-doup` entry is unchanged

#### Scenario: Listed in a development build

- **GIVEN** doup `0.0.0-dev`, an ecosystem `use: doup@^0.2`, & a `doup.lock` with entries for `ecosystem-doup` at
  `0.1.6` & for `doup@^0.2`
- **WHEN** the plugins are locked
- **THEN** the `doup@^0.2` entry is kept & the `0.1.6` entry is removed, as a listed `doup` wins

### Requirement: Every command that locks handles it alike

When doup is a release, setting up, adding, removing, locking, locking with an upgrade & upgrading a repo SHALL each
lock the implicit ecosystem as locking does: keep its entry for doup's version, or resolve one, & remove the entries of
other versions. Only adding or removing an ecosystem named `doup` changes which `doup` ecosystem is locked: a listed one
wins, & there is never a second.

#### Scenario: Set up

- **GIVEN** doup `0.2.0` & a repo with no `doup.lock`
- **WHEN** it is set up
- **THEN** `doup.lock` has an entry for `ecosystem-doup` at tag `0.2.0`, with no requirement

#### Scenario: Another plugin added or removed

- **GIVEN** doup `0.2.0`, ecosystems `go@^0.1` & `bun@^0.1`, & a `doup.lock` locking them & `ecosystem-doup` at `0.2.0`
- **WHEN** `npm` is added, or `bun` is removed
- **THEN** the `ecosystem-doup` entry is kept as it was, without reaching its registry

#### Scenario: Upgraded

- **GIVEN** doup `0.2.0`, & a `doup.lock` with an entry for `ecosystem-doup` at `0.2.0` whose tag has since moved to
  another digest
- **WHEN** every plugin is upgraded
- **THEN** the entry is locked to `0.2.0` at the new digest & reported upgraded, & nothing is reported removed

#### Scenario: Upgraded from an older doup

- **GIVEN** doup `0.2.0` & a `doup.lock` with an entry for `ecosystem-doup` at `0.1.6`
- **WHEN** every plugin is upgraded
- **THEN** an entry for `0.2.0` is added & reported added, & the `0.1.6` entry is removed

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
