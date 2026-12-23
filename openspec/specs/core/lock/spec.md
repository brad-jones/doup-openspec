# core/lock Specification

## Purpose

Defines how doup locks a repo config's image plugins: pinning each to an exact tag & digest in `doup.lock`, keeping what
is already locked unless asked to upgrade it, & removing what is no longer used.

## Requirements

### Requirement: Locking finds the repo config

Locking SHALL find the repo config from a start directory (the current directory by default) the same way loading does,
& lock it into the `doup.lock` beside it. With no repo config it SHALL fail with a "no config" error saying where it
looked.

#### Scenario: From a subdirectory

- **GIVEN** a repo with `doup.yaml` at its root
- **WHEN** locking starts from its `src/` directory
- **THEN** it locks that `doup.yaml` into the `doup.lock` beside it

#### Scenario: No config

- **WHEN** locking starts in a repo without a repo config
- **THEN** it fails with a "no config" error, & nothing is written

### Requirement: Locking reads the config as written

Locking SHALL read the repo config as it is written in its file, ignoring every env override, as the lock is for the
file.

#### Scenario: Env override ignored

- **GIVEN** `doup.yaml` with `platform.use: github@^1` & `DOUP_REPO_PLATFORM__USE=github@^2` set
- **WHEN** it is locked
- **THEN** the lock pins `github@^1`

### Requirement: A range locks its highest matching tag

A plugin whose `use` has a version range SHALL be locked to the highest of its image's tags that is a version in the
range, & that tag's digest. When no tag matches, locking SHALL fail with an error naming the plugin, its image & its
range.

#### Scenario: Highest in range

- **GIVEN** `use: bun@^0.1` & tags `0.1.2`, `0.1.3`, `0.2.0` & `latest`
- **WHEN** it is locked
- **THEN** it is locked to tag `0.1.3` & its digest

#### Scenario: No match

- **GIVEN** `use: bun@^3` & no tag in that range
- **WHEN** it is locked
- **THEN** locking fails naming the plugin, its image & `^3`, & nothing is written

### Requirement: An exact tag locks its digest

A plugin whose `use` has an exact tag, or none (ie: `latest`), SHALL be locked to that tag & its digest.

#### Scenario: Latest

- **WHEN** a plugin with `use: bun` is locked
- **THEN** it is locked to tag `latest` & the digest `latest` has now

### Requirement: Pinned & script plugins aren't locked

A plugin whose `use` is pinned to a digest, or is a script, SHALL be left out of the lock & SHALL NOT reach any
registry.

#### Scenario: Pinned digest

- **WHEN** a config with `use: ghcr.io/acme/doup-npm@sha256:ab…` is locked
- **THEN** the lock has no entry for it & no registry is asked about it

### Requirement: Locked plugins stay locked

A plugin that already has a matching entry in the lock SHALL keep it as it is, without reaching its registry, even when
a newer tag is now in its range or its tag now has another digest.

#### Scenario: Newer version available

- **GIVEN** `use: bun@^0.1` locked to `0.1.3`, & a newer tag `0.1.4`
- **WHEN** it is locked again
- **THEN** it stays locked to `0.1.3`, & no registry is asked about it

#### Scenario: Range edited

- **GIVEN** `use: bun@^0.1` locked to `0.1.3`, then edited to `bun@^0.2`
- **WHEN** it is locked again
- **THEN** `bun@^0.2` is resolved & locked, & the `^0.1` entry is removed

### Requirement: Upgrading re-resolves plugins

Locking SHALL be able to upgrade every plugin, or the plugins named, re-resolving them as though they had no entry: a
range to its highest matching tag, an exact tag to its digest now. It SHALL never change the repo config. Naming a
plugin the config doesn't have SHALL fail before anything is resolved.

#### Scenario: Upgrade within range

- **GIVEN** `use: bun@^0.1` locked to `0.1.3`, & a newer tag `0.1.4`
- **WHEN** it is locked with an upgrade of `bun`
- **THEN** it is locked to `0.1.4`, & `doup.yaml` is unchanged

#### Scenario: Moved tag

- **GIVEN** `use: bun` locked to `latest` at one digest, & `latest` since moved to another
- **WHEN** every plugin is upgraded
- **THEN** it is locked to `latest` at the new digest

#### Scenario: Unknown plugin

- **WHEN** locking is asked to upgrade `nope`, which the config doesn't have
- **THEN** it fails naming `nope`, & nothing is resolved or written

### Requirement: Unused entries are removed

Entries that none of the plugins locked uses any more (the repo config's, & the implicit `doup` ecosystem of a release,
see the doup-ecosystem capability) SHALL be removed from the lock, except the implicit `doup` ecosystem's exact-tag
entries, which a build of doup that isn't a release keeps while no ecosystem the repo config lists is named `doup`.

#### Scenario: Plugin removed

- **GIVEN** a lock with entries for `bun@^0.1` & `npm@^1`, & a config that only uses `bun@^0.1`
- **WHEN** it is locked
- **THEN** only the `bun@^0.1` entry remains

#### Scenario: Implicit doup ecosystem in a development build

- **GIVEN** doup `0.0.0-dev`, a lock with entries for `bun@^0.1` & `ecosystem-doup` at `0.1.6`, & a config that only
  uses `bun@^0.1`
- **WHEN** it is locked
- **THEN** both entries remain, & nothing is reported removed

### Requirement: The lock is written only when it changed

The lock SHALL be written only when its content changed, & only once every plugin has been locked. A failure to lock any
plugin SHALL leave the lock file as it was.

#### Scenario: Unchanged

- **GIVEN** a lock that already pins every plugin & has no unused entries
- **WHEN** it is locked
- **THEN** the file isn't written

#### Scenario: Registry fails

- **GIVEN** two plugins to resolve, & a registry that fails for the second
- **WHEN** it is locked
- **THEN** locking fails naming the second plugin & the registry's error, & the lock file is unchanged

### Requirement: Locking reports what it did

Locking SHALL report the lock file's path, every locked plugin in config order with its image, tag, digest & whether it
was kept, added or upgraded, every entry removed, & whether the file was written.

#### Scenario: Report

- **GIVEN** a config with `bun@^0.1` already locked & a new `npm@^1`, & a lock with an unused `go@^1` entry
- **WHEN** it is locked
- **THEN** the report has `bun` kept & `npm` added with their tags & digests, `go@^1` removed, & the file written
