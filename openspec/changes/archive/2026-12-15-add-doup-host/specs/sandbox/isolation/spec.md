# Spec Delta

## MODIFIED Requirements

### Requirement: A runtime has at most one gateway

A runtime SHALL start at most one gateway: a long running container, described & started like any other, that is the
only container with a route to the outside network, apart from those in direct sandboxes. Starting a second gateway on
the same runtime SHALL fail.

#### Scenario: Gateway reaches the network

- **GIVEN** a started gateway
- **WHEN** it connects to a server reachable from the machine doup runs on
- **THEN** the connection succeeds

#### Scenario: Second gateway

- **GIVEN** a runtime with a started gateway
- **WHEN** another gateway is started on it
- **THEN** the call fails, & the first gateway keeps running

### Requirement: Every other container runs in a sandbox

Every container other than the gateway SHALL run in a sandbox: either started as a long running process or run to
completion. A sandbox SHALL be a network of its own, with no route to any other sandbox. Unless it is direct, it SHALL
also have no route to the outside network or the host.

#### Scenario: No route out

- **GIVEN** a sandbox with the gateway
- **WHEN** a container in it connects to a public address
- **THEN** the connection fails

#### Scenario: Host unreachable

- **GIVEN** a server listening on every address of the machine doup runs on
- **WHEN** a container in a sandbox that isn't direct connects to any of those addresses
- **THEN** the connection fails

#### Scenario: Other sandboxes unreachable

- **GIVEN** sandboxes `a` & `b`, with a container listening in `b`
- **WHEN** a container in `a` connects to it
- **THEN** the connection fails

### Requirement: A sandbox may be offline

A sandbox created without the gateway, & not direct, SHALL have no route anywhere, & SHALL report no gateway network.

#### Scenario: Offline sandbox

- **GIVEN** a sandbox created without the gateway & not direct
- **WHEN** a container in it connects to any address outside the sandbox
- **THEN** the connection fails

## ADDED Requirements

### Requirement: A sandbox may be direct

A sandbox created direct SHALL have a route of its own to the outside network & no gateway, & SHALL report no gateway
network. It SHALL still have no route to any other sandbox. Asking for a direct sandbox with the gateway SHALL fail with
an invalid description error.

#### Scenario: Direct sandbox reaches the network

- **GIVEN** a direct sandbox
- **WHEN** a container in it connects to a server reachable from the machine doup runs on
- **THEN** the connection succeeds

#### Scenario: Direct sandbox stays apart

- **GIVEN** a direct sandbox `a` & a sandbox `b`, with a container listening in `b`
- **WHEN** a container in `a` connects to it
- **THEN** the connection fails

#### Scenario: Direct with the gateway

- **WHEN** a sandbox is asked for direct & with the gateway
- **THEN** the call fails with an invalid description error, & nothing is created

#### Scenario: Capabilities still dropped

- **WHEN** a container running as root in a direct sandbox reads its own effective capabilities
- **THEN** it has none
