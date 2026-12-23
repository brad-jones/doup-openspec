# core/upgrade Specification

## Purpose

Defines how doup upgrades the image plugins of a repo config: re-resolving every one of them into `doup.lock`, finding
newer releases their ranges don't reach, & raising those ranges in the repo config when asked.

## Requirements

### Requirement: Upgrading finds the repo config

Upgrading SHALL find the repo config from a start directory (the current directory by default) the same way locking
does, & read it as written, ignoring every env override. With no repo config it SHALL fail with a "no config" error
saying where it looked, & write nothing.

#### Scenario: From a subdirectory

- **GIVEN** a repo with `doup.yaml` at its root
- **WHEN** upgrading starts from its `src/` directory
- **THEN** it upgrades the plugins of that `doup.yaml` into the `doup.lock` beside it

#### Scenario: No config

- **WHEN** upgrading starts in a repo without a repo config
- **THEN** it fails with a "no config" error, & nothing is written

#### Scenario: Env override ignored

- **GIVEN** `doup.yaml` with `platform.use: github@^0.1` & `DOUP_REPO_PLATFORM__USE=github@^0.2` set
- **WHEN** the plugins are upgraded
- **THEN** `github@^0.1` is the range resolved & locked

### Requirement: Every image plugin is re-resolved

Upgrading SHALL re-resolve every image plugin of the repo config, the platform's included, as locking's upgrade of every
plugin does: a range to its highest matching tag, an exact tag to its digest now. Plugins pinned to a digest & scripts
SHALL be left out, & SHALL NOT reach any registry. Entries no plugin uses SHALL be removed from the lock, as locking's
"Unused entries are removed" defines.

#### Scenario: Upgrade within range

- **GIVEN** `use: go@^0.1` locked to `0.1.3`, & a newer tag `0.1.4`
- **WHEN** the plugins are upgraded
- **THEN** `go` is locked to `0.1.4`, & `doup.yaml` is unchanged

#### Scenario: Platform upgraded too

- **GIVEN** `platform.use: github@^0.1` locked to `0.1.0`, & a newer tag `0.1.1`
- **WHEN** the plugins are upgraded
- **THEN** `github` is locked to `0.1.1`

#### Scenario: Pinned digest

- **GIVEN** an ecosystem with `use: ghcr.io/acme/doup-npm@sha256:ab…`
- **WHEN** the plugins are upgraded
- **THEN** it is left out of the report & no registry is asked about it

### Requirement: Newer releases outside a range are found

For each plugin whose `use` has a version range, upgrading SHALL find its image's newest release: its highest tag that
is a version & not a pre-release. When that release is outside the range, & the range matches no tag or the release is
higher than the tag the range resolves to, it SHALL be reported as a newer release outside the range. Without `latest`,
the range SHALL be left as it is.

#### Scenario: Newer minor before 1.0

- **GIVEN** `use: go@^0.1`, & tags `0.1.3` & `0.2.0`
- **WHEN** the plugins are upgraded
- **THEN** `go` is locked to `0.1.3`, & `0.2.0` is reported as a newer release outside `^0.1`

#### Scenario: Pre-release ignored

- **GIVEN** `use: go@^0.1`, & tags `0.1.3` & `0.2.0-rc.1`
- **WHEN** the plugins are upgraded
- **THEN** no newer release is reported

### Requirement: A range that matches nothing names the newest release

Without `latest`, a range that matches no tag SHALL fail upgrading as locking fails, naming the plugin, its image & its
range, & also naming its image's newest release & saying `latest` upgrades to it. Nothing SHALL be written.

#### Scenario: Only a newer release

- **GIVEN** `use: go@^0.1`, & only a tag `0.2.0`
- **WHEN** the plugins are upgraded
- **THEN** upgrading fails naming `go`, its image & `^0.1`, & `0.2.0` & `latest`, & neither file is changed

### Requirement: Latest raises ranges to the newest release

With `latest`, each range that has a newer release outside it SHALL be replaced in its `use` by a caret range on that
release, the rest of the `use` kept as written (eg: `go@^0.1` becomes `go@^0.2.0`), & the plugin locked to it, its old
range's entry removed. Exact tags, `latest` among them, SHALL be left as they are.

#### Scenario: Range that matched nothing raised

- **GIVEN** `use: go@^0.1`, & only a tag `0.2.0`
- **WHEN** the plugins are upgraded with `latest`
- **THEN** `doup.yaml` has `use: go@^0.2.0`, & `go` is locked to `0.2.0`

#### Scenario: Range raised

- **GIVEN** `use: go@^0.1` locked to `0.1.3`, & tags `0.1.3` & `0.2.0`
- **WHEN** the plugins are upgraded with `latest`
- **THEN** `doup.yaml` has `use: go@^0.2.0`, `go` is locked to `0.2.0`, & the `go@^0.1` entry is removed

#### Scenario: Full image reference

- **GIVEN** `use: ghcr.io/acme/doup-npm@~1.2`, & tags `1.2.5` & `2.0.0`
- **WHEN** the plugins are upgraded with `latest`
- **THEN** `doup.yaml` has `use: ghcr.io/acme/doup-npm@^2.0.0`

#### Scenario: Exact tag kept

- **GIVEN** `use: go:0.1.3`, & a tag `0.2.0`
- **WHEN** the plugins are upgraded with `latest`
- **THEN** its `use` is unchanged, & it is locked to `0.1.3`'s digest now

### Requirement: Upgrading writes only what changed

Upgrading SHALL resolve every plugin before writing anything, & then write the repo config only when a range was raised,
& the lock only when its content changed, the config first. A failure to resolve any plugin SHALL leave both files as
they were. The config SHALL keep its comments & formatting.

#### Scenario: Registry fails

- **GIVEN** two plugins with newer releases outside their ranges, & a registry that fails for the second
- **WHEN** the plugins are upgraded with `latest`
- **THEN** upgrading fails naming the second plugin & the registry's error, & neither file is changed

#### Scenario: Comments kept

- **GIVEN** a `doup.yaml` with a comment above `go`'s `use`
- **WHEN** its range is raised
- **THEN** the comment is still above it

#### Scenario: Nothing to change

- **GIVEN** every plugin already locked to its range's highest tag & digest, & no newer release outside any range
- **WHEN** the plugins are upgraded
- **THEN** neither file is written

### Requirement: Upgrading can be planned before it's applied

Upgrading SHALL be able to be planned without writing anything: the plan resolves everything & reports exactly what
applying it would do. Applying a plan SHALL write exactly what it reported, without reaching any registry again.

#### Scenario: Dry run with latest

- **GIVEN** `use: go@^0.1` & a newer release `0.2.0`
- **WHEN** the plugins' upgrade is planned with `latest`
- **THEN** the plan has `go`'s range raised to `^0.2.0` & locked to `0.2.0`, & neither file is changed

#### Scenario: Applying a plan

- **GIVEN** a plan that locks `go` to `0.1.4`, & a tag `0.1.5` published after it was planned
- **WHEN** the plan is applied
- **THEN** `go` is locked to `0.1.4`, & no registry is reached

### Requirement: Upgrading reports what it did

Upgrading SHALL report the config & lock file paths, every upgraded plugin in config order with its name, image, its
`use` before & after, the tag it was locked to before (if any), the tag & digest it is locked to now, whether it was
kept, added or upgraded & any newer release outside its range, every lock entry removed, & whether each file was
written.

#### Scenario: Report

- **GIVEN** `github@^0.1` locked to its highest tag, `go@^0.1` locked to `0.1.3` with tags `0.1.4` & `0.2.0`, & an
  unused `bun@^0.1` entry
- **WHEN** the plugins are upgraded
- **THEN** the report has `github` kept, `go` upgraded from `0.1.3` to `0.1.4` with `0.2.0` outside its range, the
  `bun@^0.1` entry removed, the config not written & the lock written
