# Spec Delta

## ADDED Requirements

### Requirement: Images declare the dependencies of the same release

An official image that depends on another official image (the Go ecosystem plugin's notes plugin) SHALL declare it as
the label its plugin interface names, holding the dependency's image of the same release pinned by digest. The release
SHALL publish the dependency before the images that declare it, & SHALL smoke test & publish each image holding the
label it will be published with. A locally built image SHALL declare the locally built dependency by its image ID.

#### Scenario: Ecosystem image of a release

- **GIVEN** release `0.2.0`
- **WHEN** the labels of `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0` are read
- **THEN** `dev.doup.notes.github` is `github@sha256:<digest>`, & that digest is the one of
  `ghcr.io/brad-jones/doup-openspec/notes-github:0.2.0`

#### Scenario: Local build

- **WHEN** the local image of the Go ecosystem plugin is built
- **THEN** the local `notes-github` image is built first, & `dev.doup.notes.github` is its image ID
