# sandbox/runtime Specification

## Purpose

Defines the runtime that runs every container doup needs: how a runtime is opened with a strategy & closed, & how it
pulls images. It also defines what every strategy reports the same way, so the rest of doup never depends on which
strategy runs its containers.

## Requirements

### Requirement: A runtime is opened with a strategy

A runtime SHALL be opened with exactly one strategy, which decides how containers are run. Every strategy SHALL offer
the same operations, take the same container descriptions & report the same errors, so callers never depend on the
strategy. Opening SHALL fail when the strategy can't be used, eg: its daemon is unreachable.

#### Scenario: Same description, any strategy

- **GIVEN** a container description that is valid
- **WHEN** it is run by a runtime opened with any strategy
- **THEN** it is accepted as is, & its result is reported in the same form

#### Scenario: Strategy unavailable

- **WHEN** a runtime is opened with a strategy that can't reach what it runs containers with
- **THEN** opening fails with an error saying the runtime is unreachable & where it was looked for

### Requirement: Nothing strategy specific is exposed

A runtime SHALL NOT expose any strategy's own identifiers or types, eg: container ids, network names or a client
library's types. Containers, sandboxes & the gateway SHALL be handled only through what the runtime returns.

#### Scenario: Results hold no strategy types

- **WHEN** a container is run to completion
- **THEN** its result holds its exit code & output, & nothing that identifies it to the strategy

### Requirement: Closing a runtime removes everything it created

Closing a runtime SHALL stop & remove every container, sandbox & gateway it created that is still around. After it is
closed, every operation on it, or on anything it created, SHALL fail with a "closed" error. Closing SHALL be safe to
call more than once.

#### Scenario: Sandbox left open

- **GIVEN** a runtime with a sandbox that was never closed
- **WHEN** the runtime is closed
- **THEN** the sandbox, its containers & the gateway are removed

#### Scenario: Use after close

- **GIVEN** a closed runtime
- **WHEN** a container is started on it
- **THEN** the call fails with the "closed" error

### Requirement: A runtime is safe for concurrent use

A runtime, & every sandbox, gateway & process it returns, SHALL be safe to use from several goroutines at once. Running
a container SHALL only block its own caller.

#### Scenario: Concurrent runs

- **WHEN** two containers are run to completion at the same time in one sandbox
- **THEN** both run concurrently & each caller gets its own result

### Requirement: Images are pulled when missing, once

A container's image SHALL be pulled when the runtime doesn't have it yet. Concurrent requests for the same missing image
SHALL share one pull. A pull that fails SHALL be reported as an image pull error naming the image.

#### Scenario: Concurrent pulls of one image

- **GIVEN** an image the runtime doesn't have
- **WHEN** two containers of that image are started at the same time
- **THEN** the image is pulled once & both containers start

#### Scenario: Missing image

- **WHEN** a container's image doesn't exist in its registry
- **THEN** the call fails with an image pull error naming the image, & no container is created

### Requirement: Images may be pinned by digest

A container's image SHALL be accepted as a reference with a tag, a digest or both. When a digest is given, the image run
SHALL be the one with that digest.

#### Scenario: Image by digest

- **WHEN** a container is run with `registry.example.com/plugin@sha256:<digest>`
- **THEN** the image run is the one with that digest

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

### Requirement: Failures are typed

Every strategy SHALL report these failures as distinct error types that callers can test for: the runtime is
unreachable, the runtime is too old for what was asked, an image can't be pulled, a description is invalid (with the
reason), a container exited non-zero (with its result), & the runtime or sandbox is closed. Cancellation SHALL be
reported as the context's own error.

#### Scenario: Invalid description

- **WHEN** a container is described with no image
- **THEN** the call fails with an invalid description error giving the reason, & nothing is created

### Requirement: Container operations are traced & logged

Each pull, gateway start, sandbox creation & removal, & container start or run SHALL be recorded as a trace span
carrying the image & the outcome. Cleanup failures that don't fail the call, eg: a container that couldn't be removed,
SHALL be logged as warnings. Neither SHALL ever hold a container's env values or file contents.

#### Scenario: Removal fails

- **WHEN** a container exits but can't be removed
- **THEN** the run's result is still returned, & a warning naming the container's image is logged

#### Scenario: Env values stay out of telemetry

- **WHEN** a container is run with env `TOKEN=abc123`
- **THEN** no span or log record holds `abc123`
