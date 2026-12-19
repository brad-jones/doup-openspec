# Spec Delta

## ADDED Requirements

### Requirement: A runtime reports an image's labels

A runtime SHALL report the labels of an image, given as a reference or a local identity, pulling it first as a
container's image would be pulled when the runtime doesn't have it. An image without labels SHALL have none, not fail. A
local identity SHALL never be pulled.

#### Scenario: Labelled image

- **GIVEN** an image built with the label `dev.doup.notes.github=ghcr.io/acme/notes-github@sha256:<64 hex>`
- **WHEN** its labels are asked for
- **THEN** they hold that label & value

#### Scenario: Image not pulled yet

- **GIVEN** a runtime that doesn't have `registry.example.com/plugin@sha256:<digest>`
- **WHEN** its labels are asked for
- **THEN** the image is pulled once, & its labels are reported

#### Scenario: Local identity

- **GIVEN** the local identity of an image the runtime has
- **WHEN** its labels are asked for
- **THEN** they are reported, & nothing is pulled

#### Scenario: Missing image

- **WHEN** the labels of an image that doesn't exist in its registry are asked for
- **THEN** the call fails with an image pull error naming the image
