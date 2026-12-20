# core/doup-ecosystem Specification

## Purpose

Defines the `doup` ecosystem doup adds to every repo by itself, so that a repo's doup config & lock file are kept up to
date without anyone naming the plugin that does it.

## ADDED Requirements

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

### Requirement: Its dependencies are updated like any other

The implicit ecosystem SHALL discover the repo's plugins as dependencies, & its updates SHALL become pull requests like
any ecosystem's, with release notes where its notes plugin finds them, keyed by its name `doup`.

#### Scenario: A pull request

- **GIVEN** doup `0.2.0`, `use: go@^0.1` locked to `0.1.3` & a newer `0.1.5`
- **WHEN** the repo is updated
- **THEN** a pull request for the `doup` ecosystem's update of that image to `0.1.5`, changing `doup.lock`, is opened
