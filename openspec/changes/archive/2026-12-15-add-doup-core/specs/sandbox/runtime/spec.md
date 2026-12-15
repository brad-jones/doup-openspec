# Spec Delta

## ADDED Requirements

### Requirement: A runtime reports an image's local identity

A runtime SHALL report the local identity of an image it already has, given by a reference with a tag: a content digest
(`sha256:` & 64 hex chars) that names exactly that image as the runtime has it. It SHALL never pull the image, & SHALL
report that it doesn't have an image rather than fail.

#### Scenario: Image present

- **GIVEN** a runtime that has `ghcr.io/acme/doup-npm:dev`
- **WHEN** its local identity is asked for
- **THEN** it is a `sha256:` content digest, & nothing is pulled

#### Scenario: Image absent

- **GIVEN** a runtime that doesn't have `ghcr.io/acme/doup-npm:dev`
- **WHEN** its local identity is asked for
- **THEN** the runtime reports it doesn't have it, without failing, & nothing is pulled

#### Scenario: Retagged

- **GIVEN** a runtime that has `ghcr.io/acme/doup-npm:dev`, whose local identity was reported
- **WHEN** another image is built & tagged `ghcr.io/acme/doup-npm:dev`
- **THEN** the tag's local identity is now the new image's, & the old identity never names the new image: it runs the
  old image while the runtime still has it, & otherwise fails as removed

### Requirement: Containers may run an image by its local identity

A container's image SHALL also be accepted as a local identity the runtime reported. The image run SHALL be exactly the
one it names, & it SHALL never be pulled: when the runtime no longer has it, the container SHALL fail with an image pull
error naming it, & nothing SHALL be created.

#### Scenario: Run by local identity

- **GIVEN** the local identity of `ghcr.io/acme/doup-npm:dev`
- **WHEN** a container is run with that identity as its image
- **THEN** it runs that exact image, & nothing is pulled

#### Scenario: Image removed

- **GIVEN** a local identity of an image the runtime has since removed
- **WHEN** a container is run with it
- **THEN** the call fails with an image pull error naming it, nothing is pulled, & no container is created
