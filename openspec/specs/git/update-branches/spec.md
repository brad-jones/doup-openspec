# git/update-branches Specification

## Purpose

Defines how doup names the branch each dependency update is pushed to. Names are stable across runs & always valid, &
every branch doup owns is recognisable by its prefix.

## Requirements

### Requirement: Every doup branch has the prefix

Every update branch name SHALL start with `doup/`, the prefix that marks a branch as doup's own. The prefix SHALL be
available to callers, so they can tell doup's branches from everyone else's.

#### Scenario: Prefix

- **WHEN** any update branch is named
- **THEN** its name starts with `doup/`

### Requirement: Update branch name

An update branch SHALL be named `doup/<plugin>/<kind>/<dependency>-<hash>`:

- `<plugin>` is the name of the plugin that found the dependency (see `config/repo-config`);
- `<kind>` is `next` for an update to the next version, or `latest` for one to the latest (likely breaking) version;
- `<dependency>` is the dependency's name;
- `<hash>` is 8 lowercase hex characters.

#### Scenario: Next version

- **WHEN** the plugin `cargo` updates the dependency `serde` to its next version
- **THEN** the branch is `doup/cargo/next/serde-<hash>`

#### Scenario: Latest version

- **WHEN** the plugin `cargo` updates `serde` to its latest version
- **THEN** the branch is `doup/cargo/latest/serde-<hash>`, distinct from the `next` branch

### Requirement: The hash identifies the dependency

`<hash>` SHALL be derived from the plugin's name, the dependency's name & its registry (if any) alone, so the same
dependency always gets the same branch & distinct dependencies distinct branches. An empty registry SHALL be the same as
none. A plugin's version & config SHALL NOT affect it.

#### Scenario: Stable across runs & versions

- **WHEN** the same plugin name, dependency & registry are named twice, with the plugin at different versions
- **THEN** both names are identical

#### Scenario: Different registries

- **WHEN** two dependencies with the same name & plugin but different registries are named
- **THEN** their branches differ

#### Scenario: Empty registry

- **WHEN** a dependency is named once with an empty registry & once with none
- **THEN** both names are identical

### Requirement: Names are always valid & equally deep

`<plugin>` & `<dependency>` SHALL be made valid branch name parts, as they are only for humans. Characters git refuses
SHALL be replaced or dropped, `/` SHALL become `-`, & each SHALL be truncated to at most 100 bytes without splitting a
character. Every update branch SHALL then be exactly four parts deep, so none is a prefix directory of another.

#### Scenario: Slashes in a dependency name

- **WHEN** the dependency is `github.com/a/b/v2`
- **THEN** its part of the name is `github.com-a-b-v2`, & the branch is four parts deep

#### Scenario: Characters git refuses

- **WHEN** the dependency's name contains spaces, `..`, `~`, `^`, `:` or ends in `.lock`
- **THEN** the branch name is still valid

#### Scenario: Very long name

- **WHEN** the dependency's name is 300 bytes long
- **THEN** its part of the name is at most 100 bytes, & the branch name is valid

### Requirement: Group branch name

A group's branch SHALL be named `doup/group/<kind>/<group>-<hash>`, where `<kind>` is `next` or `latest`, `<group>` is
the group's name made a valid ref segment & cut to 100 bytes like any other segment, & `<hash>` a short hash of the
group's whole name over input no update branch is hashed from. It SHALL be exactly as deep as an update branch.

#### Scenario: Group branch

- **WHEN** group `golang-x`'s `next` branch is named
- **THEN** it is `doup/group/next/golang-x-<hash>`, & its `latest` branch differs only in its kind

#### Scenario: Long group name

- **WHEN** a group's name is 150 bytes long
- **THEN** its segment is cut to 100 bytes, & another group sharing its first 100 bytes gets a different branch

#### Scenario: No clash with a plugin named group

- **GIVEN** a plugin named `group` with a dependency named `golang-x`
- **WHEN** its `next` update branch & group `golang-x`'s `next` branch are named
- **THEN** they are different branches
