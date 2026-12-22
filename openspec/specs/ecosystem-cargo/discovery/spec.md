# ecosystem-cargo/discovery Specification

## Purpose

Defines which Cargo declarations in a checkout are updatable dependencies, & how they are grouped, locked & attributed
to a registry.

## Requirements

### Requirement: Read-only discovery

`discoverDeps` SHALL find regular `Cargo.toml` & `Cargo.lock` files recursively, including nested packages & workspaces.
It SHALL skip `.git`, `vendor`, `node_modules`, symlinks & a `target` directory beside a `Cargo.toml`, never write
files, contact a service or run a tool, & return dependencies & occurrences in a deterministic order.

#### Scenario: Several projects

- **GIVEN** a workspace at the root excluding `tools/x`, a standalone `tools/x/Cargo.toml`, `vendor/serde/Cargo.toml` &
  `target/package/a/Cargo.toml`
- **WHEN** discovering offline
- **THEN** the root & `tools/x` contribute, the others don't

#### Scenario: No Rust project

- **WHEN** the checkout has no `Cargo.toml`
- **THEN** discovery returns `[]`

### Requirement: Declarations read

The plugin SHALL read the version requirement of every entry of `[dependencies]`, `[dev-dependencies]` &
`[build-dependencies]` (also spelled with `_`), of each `[target.<spec>.<kind>]` & of `[workspace.dependencies]`,
written as a string, an inline table, a dotted key or a `[dependencies.<name>]` table. A `package` key SHALL name the
real crate.

#### Scenario: Every table

- **GIVEN** `serde` declared in `[dependencies]`, `[dev-dependencies]`, `[target.'cfg(unix)'.build-dependencies]` &
  `[workspace.dependencies]` of one manifest
- **WHEN** discovering
- **THEN** one dependency `serde` has an occurrence for each distinct requirement

### Requirement: Declarations skipped

The plugin SHALL NOT report an entry with `workspace = true`, a `path` or a `git` source or no `version`, since those
aren't remote updates, nor the entries of `[patch]` & `[replace]`.

#### Scenario: Renamed & non-remote entries

- **GIVEN** `json = { package = "serde_json", version = "1" }`, `local = { path = "../local", version = "0.1" }`,
  `inherited = { workspace = true }` & `forked = { git = "https://example.com/forked" }`
- **WHEN** discovering
- **THEN** only `serde_json` is reported, with requirement `1`

### Requirement: Lock sources

A locked package SHALL belong to the default registry when its source is
`registry+https://github.com/rust-lang/crates.io-index` or `sparse+https://index.crates.io/`, & to an alternate registry
when its source is that registry's `sparse+` index URL, compared without a trailing `/`. A package of another source
SHALL belong to neither.

#### Scenario: Sources told apart

- **GIVEN** a lock file holding `serde` `1.0.100` from `registry+https://github.com/rust-lang/crates.io-index`,
  `1.0.200` from `sparse+https://corp.example/index/` & `1.0.150` from a git source
- **WHEN** discovering a crates.io occurrence & a `corp` occurrence of `serde`, both `^1`
- **THEN** they are locked at `1.0.100` & `1.0.200`

### Requirement: Crate names

Crate names SHALL be compared as Cargo & crates.io do: ignoring case, with `-` & `_` equal. Grouping, lock matching &
`package` renames SHALL use that comparison, & a dependency SHALL be reported under the spelling of its first
declaration.

#### Scenario: Two spellings

- **GIVEN** `a/Cargo.toml` declaring `serde_json` & `b/Cargo.toml` declaring `serde-json`, locked as `serde_json`
- **WHEN** discovering
- **THEN** one dependency has both occurrences, each locked

### Requirement: Grouping

A crate from the same registry declared in several manifests SHALL be one dependency, identified by its name & registry,
with an occurrence for each distinct manifest & requirement pair. Its `currentVersion` SHALL be its lowest locked
version, else the lowest version its requirements name, without constraints (`1.2` is `1.2.0`; a requirement naming no
lower bound, such as `*` or `<2`, is `0.0.0`).

#### Scenario: Two manifests

- **GIVEN** `a/Cargo.toml` requiring `serde` `^1.0.100` & `b/Cargo.toml` requiring `1.0.99`, locked at `1.0.100`
- **WHEN** discovering
- **THEN** one dependency `serde` at `1.0.100` has an occurrence for `a/Cargo.toml` & one for `b/Cargo.toml`, each
  locked at `1.0.100`

### Requirement: Lock files

An occurrence's `lockPath` SHALL be the `Cargo.lock` of its workspace root: the manifest's own directory when it has a
`[workspace]` table, else the nearest ancestor whose manifest has a `[workspace]` table that doesn't exclude it, else
the manifest's own directory. A missing lock file SHALL give a null `lockPath` & `lockedVersion`.

#### Scenario: Workspace member

- **GIVEN** a root manifest with `[workspace]` & `crates/a/Cargo.toml`, & a `Cargo.lock` at the root
- **WHEN** discovering `crates/a`'s dependencies
- **THEN** their `lockPath` is `Cargo.lock`

#### Scenario: Excluded member

- **GIVEN** a root workspace excluding `tools/x`, & `tools/x/Cargo.lock`
- **WHEN** discovering `tools/x`'s dependencies
- **THEN** their `lockPath` is `tools/x/Cargo.lock`

#### Scenario: Library without a lock file

- **WHEN** a standalone crate has no `Cargo.lock`
- **THEN** its occurrences have a null `lockPath` & `lockedVersion`

### Requirement: Locked versions

An occurrence's `lockedVersion` SHALL be the highest locked package of that name & registry that satisfies its
requirement, & null when there is none.

#### Scenario: Two majors locked

- **GIVEN** a lock file holding `syn` `1.0.109` & `2.0.50`, & a requirement `^2`
- **WHEN** discovering
- **THEN** the occurrence is locked at `2.0.50`

### Requirement: Default & alternate registries

A dependency with no `registry` key SHALL have a null registry, & the default registry's source replacement in the
repo's Cargo config SHALL only change where it is looked up. A dependency with `registry = "<name>"` SHALL have the
registry's sparse index URL, from the closest Cargo config of its workspace root (where Cargo runs, so never a member's;
the file without the extension comes before `config.toml`, as in Cargo) or a setting, with a trailing `/` & without
`sparse+`.

#### Scenario: Closest config wins

- **GIVEN** `.cargo/config.toml` defining registry `corp` at one index & `tool/.cargo/config.toml` defining it at
  another
- **WHEN** a manifest in `tool/` & one at the root depend on a crate from `corp`
- **THEN** they are two dependencies, one for each index

### Requirement: Unusable registries

A dependency whose registry can't be resolved to a sparse index SHALL be skipped with a warning, not fail discovery,
since Cargo can't use it either.

#### Scenario: Unsupported registry

- **WHEN** a dependency uses a registry with a git index or none defined
- **THEN** discovery succeeds without it & logs a warning naming the manifest & dependency

### Requirement: Invalid input

A malformed `Cargo.toml`, `Cargo.lock` or Cargo config, or a version requirement Cargo can't parse, SHALL fail discovery
with `InvalidWorkspace` naming the file, never partial results. Unreadable files SHALL give `Io`.

#### Scenario: Broken manifest

- **WHEN** `tools/Cargo.toml` has an unterminated table
- **THEN** discovery fails with `InvalidWorkspace` naming `tools/Cargo.toml`
