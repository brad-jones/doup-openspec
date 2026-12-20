# ecosystem-javascript/versions Specification

## Purpose

Defines which versions the JavaScript plugin offers for a dependency & how it rewrites a declared range.

## Requirements

### Requirement: Registry lookup

`lookupVersions` SHALL read the dependency's packument from the registry the dependency identifies (see discovery), with
that registry's credentials, & fail with `Http` when the registry can't be reached or answers with an error. A package
the registry doesn't have SHALL fail with `NotFound`. A malformed packument SHALL fail with `InvalidResponse`.

#### Scenario: Private registry

- **GIVEN** `@acme/ui` configured for `https://npm.acme.example/` with a token
- **WHEN** its versions are looked up
- **THEN** the packument is requested only from that registry & the token is sent only to it

### Requirement: Eligible versions

A version SHALL be eligible when it is a valid semver version that isn't deprecated, isn't newer than the packument's
`latest` dist-tag (so a `next` channel is never offered), & isn't a pre-release unless one is in use, ie: the
dependency's current version or a declared range names a pre-release. Versions SHALL be compared as npm does.

#### Scenario: Deprecated & channel versions

- **GIVEN** `1.0.0` in use & published `1.1.0` (deprecated), `1.2.0`, `1.3.0` (the `latest`) & `2.0.0-beta.1` (`next`)
- **WHEN** versions are looked up
- **THEN** `next` is `1.3.0`, & `1.1.0` & `2.0.0-beta.1` are never offered

### Requirement: Next & latest

`next` SHALL be the newest eligible version that every range declaring the dependency allows. `latest` SHALL be the
newest eligible version overall, left out when it equals `next`. The result SHALL be null when no eligible version is
newer than the current version: a dependency is never offered a version lower than its current one.

#### Scenario: Major available

- **GIVEN** `^1.2.3` declared, locked at `1.2.5`, & `1.4.0` & `2.0.0` published
- **WHEN** versions are looked up
- **THEN** `next` is `1.4.0` & `latest` is `2.0.0`

#### Scenario: Up to date

- **GIVEN** `^1.4.0` declared, locked at `1.4.0` & nothing newer published
- **THEN** the result is null

#### Scenario: No latest tag

- **GIVEN** a packument without a `latest` dist-tag
- **THEN** no version is capped by it, & the newest eligible version is offered

#### Scenario: Everything deprecated

- **GIVEN** every newer version is deprecated
- **THEN** the result is null

#### Scenario: Already ahead

- **GIVEN** `^2.0.0-rc.1` in use, with the `latest` dist-tag at `1.9.0`
- **THEN** the result is null

#### Scenario: Two ranges

- **GIVEN** `^1.0.0` & `~1.2.0` declare the dependency, & `1.2.9` & `1.3.0` are published
- **THEN** `next` is `1.2.9`

### Requirement: Range bumping

An update SHALL rewrite each declaration keeping its style: `^1.2` becomes `^1.9`, `~1.2.3` becomes `~1.2.7`, `1.x`
becomes `2.x`, an exact version becomes the exact new version, & `*` & dist-tags never change. Any other range (eg:
`>=1.2 <2`) SHALL be kept when it allows the new version, else replaced by `^<new>`.

#### Scenario: Styles (none of them already allows `2.1.0`)

- **WHEN** `^1.2.3`, `~1.2.3`, `1.x`, `1.2.3` & `>=1.2 <2` are updated to `2.1.0`
- **THEN** they become `^2.1.0`, `~2.1.0`, `2.x`, `2.1.0` & `^2.1.0`

### Requirement: Ranges that already allow the new version

A range that already allows the new version SHALL keep its text when its occurrence has a lock file, which moves the
dependency instead (see updates), eg: `^1.2.3` locked at `1.2.5` & updated to `1.4.0` stays `^1.2.3`. Without a lock
file nothing else records the update, so the range SHALL be bumped as usual (`^1.2.3` becomes `^1.4.0`).

#### Scenario: Locked & already allowed

- **WHEN** `^1.2.3`, locked at `1.2.5`, is updated to `1.4.0`
- **THEN** its text is left as it is

#### Scenario: Unlocked & already allowed

- **WHEN** `^1.2.3`, with no lock file, is updated to `1.4.0`
- **THEN** it becomes `^1.4.0`

### Requirement: Peer dependencies are widened

A `peerDependencies` declaration SHALL be widened rather than bumped, because raising a peer's lower bound breaks the
package's consumers: `^1.2.0` updated to `2.0.0` becomes `^1.2.0 || ^2.0.0`. A range that already allows the new version
SHALL be left alone.

#### Scenario: Widening

- **WHEN** `peerDependencies` declares `^1.2.0` & is updated to `2.0.0`
- **THEN** it becomes `^1.2.0 || ^2.0.0`
