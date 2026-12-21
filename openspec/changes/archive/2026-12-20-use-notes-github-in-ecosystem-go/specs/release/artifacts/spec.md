# Spec Delta

## ADDED Requirements

### Requirement: Images declare the dependencies of the same release

An official image that depends on another official image (the Go ecosystem plugin's notes plugin) SHALL declare it as
the label its plugin interface names, holding the dependency's image of the same release pinned by digest.

#### Scenario: Ecosystem image of a release

- **GIVEN** release `0.2.0`
- **WHEN** the labels of `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0` are read
- **THEN** `dev.doup.notes.github` is `github@sha256:<digest>`, & that digest is the one of
  `ghcr.io/brad-jones/doup-openspec/notes-github:0.2.0`

### Requirement: Dependencies are built first

The release SHALL publish an image's dependency before the images that declare it, & SHALL smoke test each image built
with the label's argument. A locally built image SHALL declare the locally built dependency by its image ID, building
the dependency first.

#### Scenario: Local build

- **WHEN** the local image of the Go ecosystem plugin is built
- **THEN** the local `notes-github` image is built first, & `dev.doup.notes.github` is its image ID

#### Scenario: Release order

- **WHEN** a release publishes its images
- **THEN** `notes-github` is pushed before `ecosystem-go`, & `ecosystem-go` is built with `dev.doup.notes.github` set to
  `github@` & the digest `notes-github` was pushed as

#### Scenario: Smoke test

- **WHEN** a release smoke tests the `ecosystem-go` image
- **THEN** it is built with a value for the `NOTES_GITHUB` build argument, which its `Dockerfile` requires
