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

### Requirement: An ecosystem's notes plugins come from its image's labels

A notes plugin of an image ecosystem SHALL be the image its ecosystem's image declares under `dev.doup.notes.<name>`, &
SHALL run exactly that image. Asking for a name the image doesn't declare SHALL fail with an "unknown notes plugin"
error naming the ecosystem & the name. A value that isn't an image pinned by digest, nor a local image ID, SHALL fail
with an "invalid notes plugin" error naming the ecosystem & the label, & nothing SHALL be started.

#### Scenario: Declared by digest

- **GIVEN** an ecosystem `go` whose image is labelled `dev.doup.notes.github=ghcr.io/acme/notes-github@sha256:<64 hex>`
- **WHEN** its notes plugin `github` is asked for
- **THEN** its containers run `ghcr.io/acme/notes-github@sha256:<64 hex>`

#### Scenario: Declared by local image ID

- **GIVEN** an ecosystem whose image is labelled `dev.doup.notes.github=sha256:<64 hex>`, an image the runtime has
- **WHEN** its notes plugin `github` is asked for, without the unlocked local images opt-in
- **THEN** its containers run that exact image, & nothing is pulled

#### Scenario: Not declared

- **GIVEN** an ecosystem `go` whose image declares no `gitlab` notes plugin
- **WHEN** its notes plugin `gitlab` is asked for
- **THEN** it fails with an "unknown notes plugin" error naming `go` & `gitlab`

#### Scenario: Not pinned

- **GIVEN** an ecosystem `go` whose image is labelled `dev.doup.notes.github=ghcr.io/acme/notes-github:1.2.3`
- **WHEN** its notes plugin `github` is asked for
- **THEN** it fails with an "invalid notes plugin" error naming `go` & `dev.doup.notes.github`, & nothing is started

## REMOVED Requirements

### Requirement: Script plugins are not supported yet

**Reason**: TypeScript script plugins now run, as `host/script-plugins` defines. Python scripts are still refused, by
that capability's "Python scripts are not supported yet".

**Migration**: None needed.
