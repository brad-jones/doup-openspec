## MODIFIED Requirements

### Requirement: Official images

Each release SHALL publish these images under `ghcr.io/brad-jones/doup-openspec`, each for `linux/amd64` & `linux/arm64`
under one tag: `proxy`, `platform-github`, `ecosystem-go`, `ecosystem-javascript` & `notes-github`.

#### Scenario: Pulled on arm64

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/platform-github:0.1.0` is pulled on a `linux/arm64` host
- **THEN** the `linux/arm64` image is pulled

#### Scenario: Notes plugin image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/notes-github:0.1.0` &
  `ghcr.io/brad-jones/doup-openspec/notes-github:latest` are pulled
- **THEN** both are the same image, for `linux/amd64` & `linux/arm64`, & it starts & exits successfully when its
  standard input closes

#### Scenario: JavaScript ecosystem image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.0` is pulled
- **THEN** it is an image for `linux/amd64` & `linux/arm64` that starts & exits successfully when its standard input
  closes

## ADDED Requirements

### Requirement: Images declare the notes plugins they depend on

An official image that depends on a notes plugin SHALL declare it with a label `dev.doup.notes.<name>`, pinned by the
digest the notes plugin's image was pushed as in the same release, so the notes plugin of release `0.1.0` is the one
that release's ecosystem plugin runs. The notes plugin's image SHALL be pushed before the images that declare it. A
local build SHALL pin the locally built notes plugin by its image ID.

#### Scenario: Release

- **GIVEN** release `0.1.0` pushed `notes-github` as digest `sha256:aaaa...`
- **WHEN** `ecosystem-javascript:0.1.0` is inspected
- **THEN** its `dev.doup.notes.github` label is `github@sha256:aaaa...`

#### Scenario: Local build

- **WHEN** the plugin images are built locally
- **THEN** `ecosystem-javascript`'s `dev.doup.notes.github` label is the image ID of the local `notes-github` image
