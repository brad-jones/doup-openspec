# release/artifacts Specification

## MODIFIED Requirements

### Requirement: Official images

Each release SHALL publish these images under `ghcr.io/brad-jones/doup-openspec`, each for `linux/amd64` & `linux/arm64`
under one tag: `proxy`, `platform-github`, `ecosystem-go`, `ecosystem-doup` & `notes-github`.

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

#### Scenario: The doup ecosystem image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-doup:0.1.0` is pulled
- **THEN** it is an image for `linux/amd64` & `linux/arm64` that starts & exits successfully when its standard input
  closes

## ADDED Requirements

### Requirement: An image is published after the plugins it depends on

An official image that depends on a notes plugin SHALL be published after that plugin's image & labelled
`dev.doup.notes.<name>` with the dependency pinned by the digest just published. `ecosystem-doup` SHALL declare
`notes-github` as `dev.doup.notes.github`. Every official image SHALL carry the label `org.opencontainers.image.source`
naming the repository.

#### Scenario: The label of a release

- **GIVEN** release `0.2.0`, whose `notes-github` image has the digest `sha256:aa…`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-doup:0.2.0` is inspected
- **THEN** its `dev.doup.notes.github` label is `ghcr.io/brad-jones/doup-openspec/notes-github@sha256:aa…`

#### Scenario: Built locally

- **GIVEN** the local images are built with `task build:doup_ecosystem_doup:image`
- **WHEN** the image is inspected
- **THEN** its `dev.doup.notes.github` label is the ID of the local `notes-github:0.0.0-dev` image
