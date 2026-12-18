## ADDED Requirements

### Requirement: A pull reports its progress

A runtime SHALL be able to be given a listener that it tells how an image pull is going: that the pull started, for each
part being downloaded how many bytes are done of how many there are (the total being unknown when it isn't known), that
a part is complete, & that the pull ended, with its error when it failed. A runtime without a listener SHALL pull
exactly as one with a listener that ignores everything.

#### Scenario: Image pulled

- **GIVEN** a runtime with a listener & an image it doesn't have
- **WHEN** a container of that image is started
- **THEN** the listener is told the pull started, each downloaded part's progress up to its total when known, each
  part's completion once & that the pull ended successfully, before the container starts

#### Scenario: Mixed parts

- **GIVEN** one part is cached & one is downloaded without a known size
- **WHEN** the pull succeeds
- **THEN** only the downloaded part is reported, with an unknown total & a completion before the pull ends

#### Scenario: No separate completion

- **WHEN** a pull succeeds after reporting 8 of 10 bytes for a part but no separate completion for it
- **THEN** the listener sees that part complete at 10 of 10 before the successful end

#### Scenario: Pull fails part way

- **WHEN** a pull fails after some of it was downloaded
- **THEN** the listener is told the pull ended with its error, & the call fails with an image pull error naming the
  image

#### Scenario: Pull fails before it starts

- **WHEN** a pull is refused before anything is downloaded, eg: the image doesn't exist
- **THEN** the listener is told the pull started, then that it ended with its error, & the call fails with an image pull
  error naming the image

#### Scenario: A caller gives up

- **GIVEN** a pull in progress that a caller stops waiting for
- **WHEN** the caller's context is cancelled
- **THEN** the pull carries on & is still reported until it ends, as the other callers may still be waiting

#### Scenario: No listener

- **WHEN** a pull fails midway without a listener
- **THEN** the caller receives the same image pull error as with a listener & no container starts

### Requirement: Pull progress is reported once per pull, one call at a time

The one pull that concurrent requests for the same missing image share SHALL report one stream of progress. A listener
SHALL never be called concurrently for one pull. Nothing SHALL be reported for an image the runtime already has, or for
a local image identity, which is never pulled.

#### Scenario: Image already present

- **GIVEN** a runtime with a listener & an image it already has
- **WHEN** a container of that image is started
- **THEN** the listener is told of nothing

#### Scenario: One progress stream for concurrent pulls

- **GIVEN** a runtime with a listener & an image it doesn't have
- **WHEN** two containers of that image are started at the same time
- **THEN** the listener is told of one pull, & both containers start

#### Scenario: Shared failure & later retry

- **GIVEN** two callers waiting on the same missing image
- **WHEN** the pull fails & a new request arrives after the failure
- **THEN** both waiters receive the failure from one pull with one progress stream, & the new request starts a new pull
  with its own stream

#### Scenario: Inspection fails

- **WHEN** the runtime cannot determine whether the image is present
- **THEN** the caller receives an inspection failure & the listener is told of nothing

#### Scenario: Local identity

- **WHEN** a container is requested by local image identity, whether still present or removed
- **THEN** the listener is told of nothing
