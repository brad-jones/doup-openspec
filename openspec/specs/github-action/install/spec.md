# github-action/install Specification

## Purpose

Defines which doup the GitHub Action runs & how it gets it: the version it runs by default or when asked, the release
archive it downloads for the runner, how it reuses a cached copy & which runners it supports.

## Requirements

### Requirement: The action runs the doup of its own release

By default the action SHALL run the doup of the release it is part of, whether it is referenced by the release's tag or
by the commit that tag points to.

#### Scenario: Referenced by tag

- **WHEN** a workflow step uses the action at `v0.2.0` with no `version` input
- **THEN** it runs doup `0.2.0`

#### Scenario: Pinned to the tag's commit

- **GIVEN** a workflow step that uses the action at the commit SHA that `v0.2.0` points to
- **WHEN** the step runs with no `version` input
- **THEN** it runs doup `0.2.0`

### Requirement: The version input picks another doup

A non-empty `version` input SHALL make the action run that version of doup instead, given with or without a `v` prefix.

#### Scenario: Older doup

- **WHEN** the action from `v0.2.0` is run with `version: v0.1.1`
- **THEN** it runs doup `0.1.1`

### Requirement: An action without a release version needs the version input

An action that isn't part of a release (eg: built from a branch or used from a checkout) SHALL fail, saying to set the
`version` input, when no `version` input is given. It SHALL fail before downloading anything.

#### Scenario: Used from a checkout

- **GIVEN** a workflow that builds the action from its checkout & uses it as a local action
- **WHEN** the step runs with no `version` input
- **THEN** the step fails saying to set the `version` input, & nothing is downloaded

### Requirement: The archive for the runner is downloaded from its release

The action SHALL download the `doup` archive for the runner's platform from that version's GitHub release (eg:
`doup-linux-arm64.tar.gz` on a Linux arm64 runner) & run the `doup` it holds.

#### Scenario: Linux x64 runner

- **WHEN** the action runs doup `0.2.0` on a Linux x64 runner
- **THEN** it downloads `doup-linux-amd64.tar.gz` from release `v0.2.0` & runs its `doup`

#### Scenario: Missing release

- **WHEN** the action is run with `version: 9.9.9` & there is no release `v9.9.9`
- **THEN** the step fails with an error naming `9.9.9` & the archive it couldn't download

### Requirement: Only Linux runners are supported

The action SHALL only run on Linux runners with an x64 or arm64 CPU. On any other runner it SHALL fail before
downloading anything, naming the platform or CPU architecture it doesn't support.

#### Scenario: macOS runner

- **WHEN** the action runs on a macOS runner
- **THEN** the step fails saying macOS isn't supported, & nothing is downloaded

#### Scenario: Unsupported CPU

- **WHEN** the action runs on a Linux runner whose CPU is neither x64 nor arm64
- **THEN** the step fails naming that CPU architecture, & nothing is downloaded

### Requirement: The archive's provenance is verified

Before running a doup it downloaded, the action SHALL verify the archive's build provenance attestation, & that it was
built by doup's own repository. When verification fails, the step SHALL fail without running doup or adding it to the
tool cache.

#### Scenario: Genuine archive

- **WHEN** the action downloads `doup-linux-amd64.tar.gz` from release `v0.2.0`
- **THEN** its provenance is verified, & then doup is run

#### Scenario: Tampered archive

- **GIVEN** an archive whose bytes differ from the one attested for its release
- **WHEN** the action downloads it
- **THEN** the step fails saying its provenance couldn't be verified, doup isn't run & nothing is cached

### Requirement: A cached doup is reused

A version of doup the runner's tool cache already holds for the runner's platform SHALL be run from the cache, without
downloading it again. A downloaded doup SHALL be added to the tool cache.

#### Scenario: Run twice in one job

- **GIVEN** a job whose first step ran the action with doup `0.2.0`
- **WHEN** a later step runs the action with doup `0.2.0` again
- **THEN** that step runs doup from the tool cache & downloads nothing

### Requirement: doup is on the PATH of later steps

After the action has installed doup, later steps of the same job SHALL be able to run that doup as `doup`.

#### Scenario: Later step runs doup

- **GIVEN** a step that ran the action with doup `0.2.0`
- **WHEN** a later step of the job runs `doup --version`
- **THEN** it reports version `0.2.0`
