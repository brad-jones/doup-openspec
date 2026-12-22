# ecosystem-cargo/versions Specification

## Purpose

Defines how the Cargo plugin chooses the versions it offers for a dependency from its registry's index.

## Requirements

### Requirement: Registry lookup

`lookupVersions` SHALL read the dependency's crate from its registry's sparse index, crates.io's by default, & SHALL NOT
use another source. A crate the registry doesn't have SHALL fail the call with `NotFound`, a refused or failed request
with `Http` & a malformed index entry with `InvalidResponse`. Crate names SHALL be looked up lower-cased in the index's
directory layout.

#### Scenario: Short & long names

- **WHEN** looking up `a`, `ab`, `syn` & `Serde`
- **THEN** the index paths are `1/a`, `2/ab`, `3/s/syn` & `se/rd/serde`

#### Scenario: Unknown crate

- **WHEN** the index answers `404` for the crate
- **THEN** the call fails with `NotFound`

### Requirement: Eligible versions

A version SHALL be eligible unless it is yanked. A prerelease SHALL only be eligible when the dependency's current
version or one of its requirements is itself a prerelease. Versions SHALL be compared by semantic version precedence,
ignoring build metadata.

#### Scenario: Yanked

- **GIVEN** published `1.0.5` (yanked) & `1.0.4`, with `1.0.3` in use
- **WHEN** looking up versions
- **THEN** `next` is `1.0.4`

#### Scenario: Prereleases

- **WHEN** `2.0.0-rc.1` is published & the dependency is at `1.4.0` with requirement `1`
- **THEN** it is not offered; with requirement `2.0.0-rc.0` & current `2.0.0-rc.0` it is

### Requirement: Cargo requirement semantics

Requirements SHALL follow Cargo's rules: a bare requirement is a caret requirement (`1.2` is `^1.2`), `^`, `~`, `=`,
`>`, `>=`, `<`, `<=` & wildcards (`1.*`) are supported & combine with commas, & a prerelease only matches a comparator
naming a prerelease of the same version.

#### Scenario: Zero major

- **GIVEN** the requirement `0.8` & published `0.8.5` & `0.9.0`
- **THEN** only `0.8.5` satisfies it

### Requirement: Next & latest

`next` SHALL be the highest eligible version that satisfies the requirement of every occurrence. `latest` SHALL be the
highest eligible version overall, when it is higher than `next`. The call SHALL return null when neither is higher than
the dependency's current version, & SHALL NOT offer a version lower than any occurrence's locked version.

#### Scenario: Next within the requirement

- **GIVEN** `1.0.100` locked with requirement `^1.0.100`, & `1.0.228` & `2.1.0` published
- **WHEN** looking up versions
- **THEN** `next` is `1.0.228` & `latest` is `2.1.0`

#### Scenario: Every consumer constrains

- **GIVEN** one occurrence requiring `>=1, <1.5` & another `^1`, & `1.4.9` & `1.6.0` published
- **WHEN** looking up versions
- **THEN** `next` is `1.4.9` & `latest` is `1.6.0`

#### Scenario: Another occurrence is locked higher

- **GIVEN** `foo = "~1.0"` locked at `1.0.0` in one project & `foo = "^1"` locked at `1.1.0` in another, & `1.0.9`,
  `1.1.0` & `1.2.0` published
- **WHEN** looking up versions
- **THEN** `next` is `1.0.0`, not `1.0.9`, & `latest` is `1.2.0`

#### Scenario: Up to date

- **WHEN** the highest eligible version is the locked one
- **THEN** the call returns null

### Requirement: Alternate registries

A dependency with a registry SHALL be looked up in that registry's index, & only that registry's token SHALL
authenticate the request. Source replacement of crates.io in the Cargo config SHALL send crates.io dependencies to the
replacement's index.

#### Scenario: Private crate

- **GIVEN** a dependency of registry `https://corp.example/index/` with a token configured
- **WHEN** looking up versions
- **THEN** the request goes to `https://corp.example/index/<path>` with that token & nowhere else

#### Scenario: Replacement with a token

- **GIVEN** crates.io replaced by the index of registry `corp`, which has a token
- **WHEN** looking up a crates.io dependency
- **THEN** the request carries `corp`'s token & no other

#### Scenario: Replaced crates.io

- **GIVEN** `[source.crates-io] replace-with = "mirror"` & `[source.mirror] registry =
  "sparse+https://m.example/index/"`
- **WHEN** looking up a crates.io dependency
- **THEN** the request goes to `https://m.example/index/<path>`, & the dependency's registry is still null
