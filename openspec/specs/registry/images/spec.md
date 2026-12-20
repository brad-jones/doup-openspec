# registry/images Specification

## Purpose

Defines how doup asks an OCI registry for an image repository's tags & for the digest a tag points at, which is all it
needs to pin plugin images in a lock file.

## Requirements

### Requirement: Repository names

A repository SHALL be an image reference without a tag or digest, read as docker reads it: the first component is the
registry when it holds a `.` or `:`, or is `localhost`. A repository with a tag or digest, or that isn't a valid
reference, SHALL fail with an invalid-reference error naming it, before any request is made.

#### Scenario: Registry with a port

- **WHEN** the tags of `localhost:5000/acme/doup-npm` are listed
- **THEN** the registry at `localhost:5000` is asked for the tags of `acme/doup-npm`

#### Scenario: Reference with a tag

- **WHEN** the tags of `ghcr.io/acme/doup-npm:1.2.3` are listed
- **THEN** it fails with an invalid-reference error naming `ghcr.io/acme/doup-npm:1.2.3`, & no request is made

### Requirement: Docker Hub

A repository on `docker.io`, or without a registry, SHALL be served by Docker Hub's registry, & a Docker Hub name with
one component SHALL be in the `library/` namespace, exactly as docker reads it, so an image is locked & pulled from the
same place.

#### Scenario: Docker Hub library image

- **WHEN** the tags of `docker.io/library/busybox` are listed
- **THEN** Docker Hub's registry is asked for the tags of `library/busybox`

#### Scenario: Docker Hub short form

- **WHEN** the tags of `docker.io/busybox` are listed
- **THEN** Docker Hub's registry is asked for the tags of `library/busybox`

### Requirement: Listing tags

Listing a repository's tags SHALL return every tag the registry has for it, following every page the registry returns,
in the order the registry gives them. A repository with no tags SHALL give an empty list.

#### Scenario: Many pages

- **GIVEN** a repository with 2,500 tags that the registry returns 1,000 at a time
- **WHEN** its tags are listed
- **THEN** all 2,500 tags are returned

#### Scenario: No tags

- **GIVEN** a repository the registry knows that has no tags
- **WHEN** its tags are listed
- **THEN** the list is empty & there is no error

### Requirement: Resolving a tag

Resolving a repository's tag SHALL give the digest docker pins `image@digest` to: for a multi-platform image, the digest
of its image index, never of one platform's manifest. Both OCI & docker manifest & index media types SHALL be accepted.
The tag SHALL be a valid OCI tag, or resolving fails before any request is made.

#### Scenario: Multi-platform image

- **GIVEN** a tag pointing at an image index for `linux/amd64` & `linux/arm64`
- **WHEN** the tag is resolved
- **THEN** the digest is the index's

#### Scenario: Single-platform image

- **GIVEN** a tag pointing at a single image manifest
- **WHEN** the tag is resolved
- **THEN** the digest is that manifest's

#### Scenario: Invalid tag

- **WHEN** the tag `^1.2` of `ghcr.io/acme/doup-npm` is resolved
- **THEN** it fails with an invalid-reference error naming the tag, & no request is made

### Requirement: Registries that don't send the digest

When a registry doesn't say which digest a tag points at, doup SHALL fetch the manifest & use the digest of its exact
bytes.

#### Scenario: No digest header

- **GIVEN** a registry that answers a manifest request without the manifest's digest
- **WHEN** a tag is resolved
- **THEN** the digest is the `sha256` of the manifest's bytes

### Requirement: HTTPS, & plain HTTP only for loopback registries

Registries SHALL be spoken to over HTTPS. Only a registry on `localhost` or a loopback address (`127.0.0.0/8`, `::1`)
MAY fall back to plain HTTP, as docker allows by default. Any other registry, private network addresses included, SHALL
never be spoken to over plain HTTP, so credentials are never sent unencrypted off the machine.

#### Scenario: Local test registry

- **GIVEN** a registry serving plain HTTP on `127.0.0.1:5000`
- **WHEN** a tag of `127.0.0.1:5000/acme/plugin` is resolved
- **THEN** it succeeds over plain HTTP

#### Scenario: Private network registry without TLS

- **GIVEN** a registry serving only plain HTTP on `10.0.0.5:5000`
- **WHEN** the tags of `10.0.0.5:5000/acme/plugin` are listed
- **THEN** it fails, & no plain HTTP request is sent to `10.0.0.5`

### Requirement: Errors

Every failure SHALL be one of: an invalid reference (repository or tag), unauthorized, not found, or any other failure
(eg: the network or an unexpected answer). Each SHALL name the repository, & the tag when there is one, & keep the
underlying cause.

#### Scenario: Missing tag

- **WHEN** `ghcr.io/acme/doup-npm:9.9.9` is resolved & the registry doesn't have that tag
- **THEN** it fails with a not-found error naming the repository & tag

#### Scenario: Unreachable registry

- **WHEN** the tags of a repository on a registry that can't be reached are listed
- **THEN** it fails with an error naming the repository, holding the network error

### Requirement: Unauthorized may mean missing

An unauthorized error SHALL say that the registry refused the credentials, or that the repository may not exist or may
not be public, & that `docker login` gives credentials. Some registries (eg: ghcr.io) answer a repository that doesn't
exist as unauthorized.

#### Scenario: Repository that doesn't exist on ghcr.io

- **WHEN** the tags of a repository that doesn't exist on ghcr.io are listed anonymously
- **THEN** it fails with an unauthorized error that says the repository may not exist or may not be public

### Requirement: Retries & cancellation

Requests that fail in a way that may pass (eg: a network error, `429` or a `5xx`) SHALL be retried a bounded number of
times with backoff. Every call SHALL stop, without further retries, once its context is cancelled, failing with the
context's error.

#### Scenario: Cancelled call

- **WHEN** a tag is being resolved & its context is cancelled
- **THEN** the call returns the context's error, & no further request is made for it

#### Scenario: Transient failure

- **GIVEN** a registry that answers `503` once, then succeeds
- **WHEN** a tag is resolved
- **THEN** it succeeds

### Requirement: Tracing

Listing tags & resolving a tag SHALL each be a span, carrying the repository (& tag), & on failure recording the error &
an error status.

#### Scenario: Failed resolve

- **WHEN** resolving a tag fails with not found
- **THEN** its span records the error & has an error status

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
