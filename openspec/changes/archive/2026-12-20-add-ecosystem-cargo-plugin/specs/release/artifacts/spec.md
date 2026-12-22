# Spec Delta

## MODIFIED Requirements

### Requirement: Official images

Each release SHALL publish these images under `ghcr.io/brad-jones/doup-openspec`, each for `linux/amd64` & `linux/arm64`
under one tag: `proxy`, `platform-github`, `ecosystem-go`, `ecosystem-cargo` & `notes-github`.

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

#### Scenario: Cargo ecosystem image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:0.1.0` is pulled
- **THEN** it is for `linux/amd64` & `linux/arm64`, & it starts & exits successfully when its standard input closes

## ADDED Requirements

### Requirement: Images declare the notes plugin they were released with

An official image that depends on a notes plugin SHALL declare it as a `dev.doup.notes.<name>` label whose value is
`<name>@<digest>`, the digest of the notes image of the same release, so the notes plugin a plugin runs with is the one
it was released with. A release SHALL publish a notes image before any image that declares it.

#### Scenario: Cargo image of a release

- **GIVEN** release `0.2.0`, which pushed `notes-github` as digest `sha256:abc...`
- **WHEN** the labels of `ecosystem-cargo:0.2.0` are read
- **THEN** `dev.doup.notes.github` is `github@sha256:abc...`

#### Scenario: Publish order

- **WHEN** a release publishes its images
- **THEN** `notes-github` is pushed before `ecosystem-cargo`
