# ecosystem-doup/updates Specification

## Purpose

Defines how the doup ecosystem plugin applies an update: what it edits in the repo config & the lock file, & what it
leaves alone.

## ADDED Requirements

### Requirement: An update edits the config & the lock

`applyUpdates` SHALL update every occurrence of the dependency to the version asked for, which must be one that
`lookupVersions` offers, else it SHALL fail with `InvalidInput` before editing. An exact tag SHALL be replaced by that
version. A range that allows it SHALL be kept & only its lock entry updated. A range that doesn't SHALL be raised to a
caret range on it (`@^0.2.1`). All occurrences SHALL move together, each by these rules. The rest of the config file
SHALL stay as it was, & nothing SHALL be committed.

#### Scenario: Within a range

- **GIVEN** `use: go@^0.1` locked to `0.1.3`
- **WHEN** it is updated to `0.1.5`
- **THEN** `doup.yaml` is unchanged & `doup.lock` locks `^0.1` to `0.1.5` & its digest

#### Scenario: Beyond a range

- **GIVEN** `use: go@^0.1` locked to `0.1.5`, with a comment above it
- **WHEN** it is updated to `0.2.1`
- **THEN** `use` is `go@^0.2.1`, the comment is as it was, & `doup.lock` locks `^0.2.1` to `0.2.1`, with no entry for
  `^0.1`

#### Scenario: An exact tag

- **GIVEN** `use: ghcr.io/acme/npm:1.2.0`, locked
- **WHEN** it is updated to `1.3.0`
- **THEN** `use` is `ghcr.io/acme/npm:1.3.0` & `doup.lock` locks the tag `1.3.0` with no requirement, & has no entry for
  `1.2.0`

#### Scenario: Two occurrences

- **GIVEN** one image used as `ghcr.io/acme/npm@^1` & as `ghcr.io/acme/npm@>=1.0.0 <3`, both locked
- **WHEN** it is updated to `2.1.0`
- **THEN** the first becomes `ghcr.io/acme/npm@^2.1.0`, the second is kept, & the lock has an entry for each, at
  `2.1.0`, & none for `^1`

#### Scenario: Not offered

- **GIVEN** a dependency whose newest release is `0.2.1`
- **WHEN** it is updated to `0.9.9`
- **THEN** the call fails with `InvalidInput` & nothing is edited

### Requirement: The lock records the registry's digest

An updated lock entry SHALL hold the digest the registry reports for the tag at that moment, & its `requirement` SHALL
be the range as the config now has it, none for an exact tag. Without a lock file the plugin SHALL NOT create one.

#### Scenario: A digest

- **GIVEN** the registry reports `sha256:aa…` for `ecosystem-go:0.1.5`
- **WHEN** `go@^0.1` is updated to `0.1.5`
- **THEN** its lock entry's digest is `sha256:aa…`

#### Scenario: No lock file

- **GIVEN** `use: go:0.1.4` & no `doup.lock`
- **WHEN** it is updated to `0.1.9`
- **THEN** `use` is `go:0.1.9` & no `doup.lock` exists

### Requirement: Other lock entries are left alone

An update SHALL only add, replace or remove the lock entries of the references it changed, whose old entries are no
longer used, as every occurrence moves. It SHALL keep every other entry, including those of plugins the config doesn't
list.

#### Scenario: An entry for another plugin

- **GIVEN** a `doup.lock` with an entry for `ecosystem-doup:0.2.0`, which `doup.yaml` doesn't name, & one for `go@^0.1`
- **WHEN** `go` is updated within its range
- **THEN** the entry for `ecosystem-doup:0.2.0` is unchanged

#### Scenario: A superseded entry

- **GIVEN** `use: ghcr.io/acme/npm:1.2.0` locked, & a lock entry for the tag `1.2.0` of another image
- **WHEN** it is updated to `1.3.0`
- **THEN** only the `1.2.0` entry of `ghcr.io/acme/npm` is removed

### Requirement: A changed workspace is refused

An update SHALL re-read the config & the lock, & fail with `InvalidWorkspace` before editing when the dependency's
occurrences are no longer as given. It SHALL resolve every digest it needs before writing any file, so a failed registry
call leaves both files as they were.

#### Scenario: Stale declaration

- **GIVEN** a dependency discovered at `^0.1` & a config that now says `^0.2`
- **WHEN** it is updated
- **THEN** the call fails with `InvalidWorkspace` & nothing is edited

#### Scenario: Registry fails

- **GIVEN** a range to raise, & a registry that fails when asked for the digest of the new tag
- **WHEN** it is updated
- **THEN** the call fails with `Http` & neither `doup.yaml` nor `doup.lock` is changed

### Requirement: Updates need the network but no tools

An update SHALL need no tool container: it SHALL NOT call `host.run`.

#### Scenario: No tool runs

- **WHEN** any update is applied
- **THEN** the plugin makes no `host.run` call
