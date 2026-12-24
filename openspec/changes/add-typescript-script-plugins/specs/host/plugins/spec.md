## MODIFIED Requirements

### Requirement: Plugins only run locked images

A plugin whose `use` is an image SHALL only run an image pinned by digest. A `use` pinned to a digest SHALL run as is.
Any other image reference SHALL run the digest its lock file entry records. A plugin with no entry in the lock file
SHALL fail to load with a "not locked" error that names the plugin & says to run `doup lock`, & nothing SHALL be
started, unless the caller opted into unlocked local images (see below). A script plugin is never locked, & runs as
`host/script-plugins` defines.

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

#### Scenario: Script without a lock

- **WHEN** a plugin with `use: ./.doup/ecosystems/apm.ts` is loaded with no lock file
- **THEN** it loads, without a "not locked" error

## REMOVED Requirements

### Requirement: Script plugins are not supported yet

**Reason**: TypeScript script plugins now run, as `host/script-plugins` defines. Python scripts are still refused, by
that capability's "Python scripts are not supported yet".

**Migration**: None needed.
