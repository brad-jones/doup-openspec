# Spec Delta

## MODIFIED Requirements

### Requirement: Plugins only run locked images

A plugin SHALL only run an image pinned by digest. A `use` pinned to a digest SHALL run as is. Any other image reference
SHALL run the digest its lock file entry records. A plugin with no entry in the lock file SHALL fail to load with a "not
locked" error that names the plugin & says to run `doup lock`, & nothing SHALL be started, unless the caller opted into
unlocked local images (see below).

#### Scenario: Locked range

- **GIVEN** `use: bun@^0.1` & a lock entry resolving `^0.1` to tag `0.1.3` & digest `sha256:01…`
- **WHEN** the plugin is loaded
- **THEN** its containers run `ghcr.io/brad-jones/doup-openspec/ecosystem-bun@sha256:01…`

#### Scenario: Pinned digest

- **WHEN** a plugin with `use: ghcr.io/acme/doup-npm@sha256:ab…` is loaded with no lock file
- **THEN** its containers run `ghcr.io/acme/doup-npm@sha256:ab…`

#### Scenario: Not locked

- **WHEN** a plugin with `use: ghcr.io/acme/doup-npm:1.2.3` is loaded & the lock file has no entry for it
- **THEN** loading fails with a "not locked" error naming the plugin & `doup lock`, & no sandbox or container is created

## ADDED Requirements

### Requirement: Unlocked local images on request

When the caller opts into unlocked local images, a plugin with an exact tag & no lock entry SHALL run the image the
runtime already has under that tag, pinned to that image's local identity, which SHALL be the plugin's image digest. It
SHALL never be pulled. A range, or a tag the runtime doesn't have, SHALL still fail as "not locked". A locked plugin
SHALL still run its locked digest.

#### Scenario: Locally built image

- **GIVEN** the opt-in, `use: ghcr.io/acme/doup-npm:dev` with no lock entry, & an image the runtime has as
  `ghcr.io/acme/doup-npm:dev`
- **WHEN** the plugin is loaded
- **THEN** its containers run that image by its local identity, & nothing is pulled

#### Scenario: Tag not present

- **GIVEN** the opt-in & `use: ghcr.io/acme/doup-npm:dev`, which the runtime doesn't have
- **WHEN** the plugin is loaded
- **THEN** loading fails with a "not locked" error naming the plugin, & nothing is pulled or created

#### Scenario: Range without a lock

- **GIVEN** the opt-in & `use: ghcr.io/acme/doup-npm@^1` with no lock entry
- **WHEN** the plugin is loaded
- **THEN** loading fails with a "not locked" error naming the plugin

#### Scenario: Locked plugin with the opt-in

- **GIVEN** the opt-in & a plugin with a lock entry
- **WHEN** it is loaded
- **THEN** its containers run the locked digest
