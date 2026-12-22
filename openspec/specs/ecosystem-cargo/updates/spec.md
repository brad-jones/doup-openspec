# ecosystem-cargo/updates Specification

## Purpose

Defines the files changed by a Cargo plugin update & the checks before & after it, so the host can commit it.

## Requirements

### Requirement: Validate the request

Before editing, `applyUpdates` SHALL check the dependency, its occurrences & the target. Invalid or escaping paths
(including through symlinks), targets that are invalid versions & targets not higher than the current version SHALL fail
with `InvalidInput`, with nothing edited or run.

#### Scenario: Escaping path

- **WHEN** an occurrence's manifest path is `../outside/Cargo.toml`
- **THEN** the call fails with `InvalidInput` without editing or running anything

### Requirement: Revalidate the worktree

`applyUpdates` SHALL check against the mounted worktree that every occurrence is still declared as given, & a manifest
or lock file that no longer holds one SHALL fail with `InvalidWorkspace` naming it, with nothing edited or run. No prior
discovery SHALL be required.

#### Scenario: Stale occurrence

- **WHEN** one of two occurrences' requirements changed since discovery
- **THEN** neither manifest is edited & the error names the stale manifest

### Requirement: Manifest edits keep their style

The plugin SHALL rewrite only the version requirement strings of the occurrences, in every table & form discovery reads,
keeping every other byte of the manifest: formatting, comments, key order & line endings.

#### Scenario: Style preserved

- **GIVEN** `serde = { version = "^1.0", features = ["derive"] } # keep` & target `1.0.228`
- **WHEN** applying the update
- **THEN** the requirement stays `^1.0`, which already allows the target, & the whole manifest is byte for byte as
  before

### Requirement: Requirement bumps

A requirement that is bare or uses `^`, `~` or `=` SHALL keep its operator & be written with the target at the precision
the requirement had: `1.0.100` becomes `1.0.228`, `^1.2` becomes `^1.9` for `1.9.4` & `1` stays `1`, & a requirement
whose text doesn't change isn't edited; wildcards keep their shape (`1.*` becomes `2.*` for `2.0.0`); a prerelease
target is written in full, also for a bare `*`.

#### Scenario: Crossing a major

- **GIVEN** `rand = "0.8"` & target `0.9.1`
- **WHEN** applying the update
- **THEN** the requirement is `0.9`

### Requirement: Other requirement forms

A requirement using `<`, `<=`, `>` or `>=`, or combining comparators, SHALL stay if it already allows the target, else
be replaced by the target as a bare requirement.

#### Scenario: Upper bound

- **GIVEN** `foo = "<2"` & target `2.3.0`
- **WHEN** applying the update
- **THEN** the requirement becomes `2.3.0`, & `>=1` with target `1.5.0` stays `>=1`

#### Scenario: Range

- **GIVEN** `foo = ">=1, <2"` & target `2.3.0`
- **WHEN** applying the update
- **THEN** the requirement becomes `2.3.0`

### Requirement: Lock files via Cargo

For each lock file of the occurrences the plugin SHALL run Cargo through `host.run`, in the directory of the lock file &
with `--manifest-path` the `Cargo.toml` beside it, so Cargo reads the `.cargo/config.toml` of that project: `cargo
update --workspace` when a requirement changed, then `cargo update --package <spec> --precise <target>` for each package
selected below. It SHALL NOT run build scripts, tests or generators, nor create a lock file.

#### Scenario: Workspace root lock

- **GIVEN** a workspace whose members' occurrences share the root `Cargo.lock`
- **WHEN** applying an update
- **THEN** Cargo runs once for that lock file, with `--manifest-path /workspace/Cargo.toml`

### Requirement: Packages moved precisely

The packages moved with `--precise` SHALL be the locked packages of the crate & registry that satisfy an occurrence's
new requirement & are below the target, or above it & picked by the resolver. Only packages a workspace member depends
on directly SHALL be moved: a version no new requirement allows, or one kept only for another package, eg: another major
pulled in transitively, SHALL stay. Other locked versions of the crate, eg: another major pulled in transitively, SHALL
never be targeted.

#### Scenario: Requirement already allowed the target

- **GIVEN** `serde = "1"` locked at `1.0.100`, target `1.0.228`
- **WHEN** applying the update
- **THEN** the manifest is unchanged & `Cargo.lock` locks `1.0.228`, via `cargo update --package serde@1.0.100 --precise
  1.0.228`

#### Scenario: Requirement bumped

- **GIVEN** `rand = "0.8"` locked at `0.8.5`, target `0.9.1`
- **WHEN** applying the update
- **THEN** the manifest says `0.9` & Cargo re-resolves the lock file with `cargo update --workspace`

#### Scenario: Resolver picked another version

- **GIVEN** `rand = "0.8"` locked at `0.8.5`, target `0.9.1`, & `cargo update --workspace` locks `0.9.0`
- **WHEN** applying the update
- **THEN** `cargo update --package rand@0.9.0 --precise 0.9.1` follows & `Cargo.lock` locks `0.9.1`

#### Scenario: Resolver picked a newer version

- **GIVEN** `foo = "^1.0.0"` locked at `1.0.0`, target `1.0.9`, & `cargo update --workspace` locks `1.1.0`
- **WHEN** applying the update
- **THEN** `cargo update --package foo@1.1.0 --precise 1.0.9` follows

#### Scenario: Alternate registry spec

- **GIVEN** `internal` locked at `1.0.0` from `sparse+https://corp.example/index/`, target `1.1.0`
- **WHEN** applying the update
- **THEN** the package is `sparse+https://corp.example/index/#internal@1.0.0`

#### Scenario: Other majors left alone

- **GIVEN** `syn` `1.0.109` locked transitively & `2.0.50` locked for the dependency
- **WHEN** updating `syn` to `2.0.60`
- **THEN** `1.0.109` stays locked

### Requirement: Package specs

The `<spec>` of `cargo update --package` SHALL be `<name>@<version>` for crates.io & `<source>#<name>@<version>` for an
alternate registry, `<source>` being the lock's `sparse+` URL.

#### Scenario: Plain spec

- **WHEN** updating a crates.io `serde` locked at `1.0.100`
- **THEN** the spec is `serde@1.0.100`

### Requirement: Cargo's environment

The plugin SHALL run Cargo with `CARGO_HOME` in `/container-cache`, trusting the proxy's CA, using the image's toolchain
instead of one named by `rust-toolchain`, & with the registry tokens & `cargo_registries_<name>_index` settings of its
config, as `CARGO_REGISTRIES_<NAME>_TOKEN` & `CARGO_REGISTRIES_<NAME>_INDEX`, with `cargo:token` as the registry's
credential provider, & with a source replacement for a `crates_io_index` other than crates.io's, unless the project's
own Cargo config replaces crates.io. Cargo SHALL reach crates.io & registries only through the sandbox's proxy.

#### Scenario: Proxy only

- **WHEN** Cargo runs in the tool container
- **THEN** its requests use the proxy configured by the host & the CA the proxy provides

### Requirement: Verify the lock

After running Cargo the plugin SHALL check that each lock file locks the target & none of the packages that rule selects
below the target, else fail with `InvalidWorkspace`. A failed tool SHALL give `Container`. The plugin SHALL never
commit.

#### Scenario: Two occurrences locked differently

- **GIVEN** one lock file holding `serde` `1.0.100` for one occurrence & `1.0.150` for another, target `1.0.228`
- **WHEN** applying the update
- **THEN** both are replaced by `1.0.228` & the verification names neither as stale

#### Scenario: Target not reached

- **WHEN** Cargo succeeds but the lock file still locks the old version
- **THEN** the call fails with `InvalidWorkspace`

### Requirement: Other edge cases

A manifest with CRLF line endings SHALL keep them. The same crate declared in two tables of one manifest SHALL have each
declaration edited. A failed Cargo run SHALL fail with `Container`.

#### Scenario: CRLF & two tables

- **GIVEN** a CRLF manifest declaring `serde` in `[dependencies]` & `[dev-dependencies]`
- **WHEN** applying an update that changes both requirements
- **THEN** both are changed & every line ending is still CRLF

#### Scenario: Cargo fails

- **WHEN** Cargo exits non-zero
- **THEN** the call fails with `Container`

### Requirement: Crates without a lock file

Occurrences without a lock file SHALL only have their manifests edited, & no tool SHALL run when no occurrence has a
lock file.

#### Scenario: Library

- **GIVEN** a standalone crate with no `Cargo.lock`
- **WHEN** applying an update
- **THEN** only `Cargo.toml` changes & `host.run` is never called
