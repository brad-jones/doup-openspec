# sandbox/docker Specification

## Purpose

Defines what the Docker strategy does beyond the intents every strategy shares: how it finds the daemon & registry
credentials, which engines it supports, how what it creates is labelled, & how leftovers are removed when doup can't
clean up after itself.

## Requirements

### Requirement: The daemon is found the way the docker CLI finds it

The Docker strategy SHALL use `DOCKER_HOST` when it is set, with `DOCKER_TLS_VERIFY` & `DOCKER_CERT_PATH`. Otherwise it
SHALL use the endpoint of the current docker context: `DOCKER_CONTEXT`, else `currentContext` in
`$DOCKER_CONFIG/config.json`. Otherwise it SHALL use the platform's default socket. An `ssh://` host SHALL fail with an
error saying it isn't supported.

#### Scenario: Current context

- **GIVEN** no `DOCKER_HOST` or `DOCKER_CONTEXT`, & a docker config whose current context is `desktop-linux`
- **WHEN** a Docker runtime is opened
- **THEN** it connects to the endpoint of the `desktop-linux` context

#### Scenario: Unreachable daemon

- **WHEN** a Docker runtime is opened & nothing answers at the daemon's address
- **THEN** opening fails with the unreachable error, holding that address

### Requirement: Registry credentials come from the docker config

Images SHALL be pulled with the credentials the docker CLI would use for their registry: `auths`, `credsStore` &
`credHelpers` in the docker config, credential helpers included. An image from a registry with no credentials SHALL be
pulled anonymously.

#### Scenario: Credential helper

- **GIVEN** a docker config with `credHelpers` naming a helper for `registry.example.com`
- **WHEN** an image from `registry.example.com` is pulled
- **THEN** the pull uses the credentials that helper returns

### Requirement: Docker Engine 28 or newer is required

Opening a Docker runtime SHALL fail with the "too old" error, naming the engine's version & the minimum, when the daemon
is older than Docker Engine 28, which sandboxes need. Only Linux containers SHALL be supported.

#### Scenario: Old engine

- **WHEN** a Docker runtime is opened against Docker Engine 27
- **THEN** opening fails with the "too old" error naming `27` & `28`

### Requirement: Everything created is labelled with its session

Each Docker runtime SHALL have a random session. Every container & network it creates for its runtime SHALL be labelled
`dev.doup.managed=true` & `dev.doup.session=<session>`, so it can be found with the docker CLI. The reaper SHALL instead
be labelled `dev.doup.managed=true` & `dev.doup.reaper=<session>`, so it never reaps itself & pruning can tell which
sessions still have a live reaper. Containers & networks, the reaper included, SHALL be named with a `doup-` prefix.

#### Scenario: Finding doup's containers

- **GIVEN** a Docker runtime with a started gateway
- **WHEN** a user lists containers with the filter `label=dev.doup.managed`
- **THEN** the gateway is listed, labelled with the runtime's session

### Requirement: A reaper removes what a crashed run left behind

A Docker runtime SHALL start a reaper alongside its first container, unless disabled. The reaper SHALL remove every
container & network labelled with the runtime's session within 10 seconds after the doup process ends, however it ended,
& then remove itself. If the reaper can't start, a warning SHALL be logged & the runtime SHALL carry on without it.

#### Scenario: doup is killed

- **GIVEN** a doup process with a Docker runtime, a gateway & a sandbox
- **WHEN** the process is killed with `SIGKILL`
- **THEN** within 10 seconds the gateway, the sandbox's network & the reaper are all removed

#### Scenario: Reaper can't start

- **WHEN** the reaper's image can't be pulled
- **THEN** a warning is logged, & containers still start & run

### Requirement: The reaper is configurable

The reaper SHALL be able to be disabled, eg: for a daemon that can't run it. Its image SHALL be able to be replaced by a
mirror. The daemon socket it is given SHALL be able to be set, & is otherwise worked out from the daemon's address. It
SHALL be able to run privileged, eg: where SELinux stops it using the socket. As it needs the daemon's socket & is never
a plugin or a tool, the reaper SHALL NOT be run under the capability policy that described containers run under.

#### Scenario: Disabled reaper

- **WHEN** a Docker runtime is opened with the reaper disabled & a container is run
- **THEN** no reaper container is started

### Requirement: Leftovers of earlier runs can be pruned

Pruning SHALL remove every container & network labelled `dev.doup.managed=true` whose session has no running reaper,
except the pruning runtime's own. It SHALL report what it removed.

#### Scenario: Prune after a crash without a reaper

- **GIVEN** a doup run with its reaper disabled was killed, leaving a gateway & a sandbox network behind
- **WHEN** another Docker runtime prunes
- **THEN** the gateway & the network are removed & reported

#### Scenario: Live runs are left alone

- **GIVEN** another doup run with its reaper running
- **WHEN** a Docker runtime prunes
- **THEN** that run's containers & networks are kept
