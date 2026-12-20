# registry/images Specification

## ADDED Requirements

### Requirement: Reading an image's labels

The client SHALL return the labels of the image a tag points at, from its config. For a multi-platform image it SHALL
read the config of the first image of its index, as every platform of an official image carries the same labels. An
image without labels SHALL give an empty map, & a tag the registry doesn't have SHALL be a not found error like any
other lookup.

#### Scenario: A labelled image

- **GIVEN** an image tag whose config has the label `org.opencontainers.image.source`
- **WHEN** its labels are read
- **THEN** that label & its value are returned

#### Scenario: A multi-platform image

- **GIVEN** a tag of an image index of `linux/amd64` & `linux/arm64` images carrying the same labels
- **WHEN** its labels are read
- **THEN** their labels are returned

#### Scenario: No labels

- **GIVEN** an image whose config has no labels
- **WHEN** its labels are read
- **THEN** the map is empty & there is no error

#### Scenario: Missing tag

- **GIVEN** a repository without the tag
- **WHEN** its labels are read
- **THEN** the error is a not found error
