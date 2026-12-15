# sandbox/isolation Specification

## Purpose

Defines how plugins are kept apart from the network, the host & each other: the one gateway that can reach the outside
network, sandboxes that can only reach that gateway, & the capability policy every container runs under.

## Requirements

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

### Requirement: The gateway joins each sandbox under an alias

A sandbox created with the gateway SHALL have the gateway joined to it before its creation returns. Containers in the
sandbox SHALL reach the gateway by the gateway's alias, & only on its address on their own sandbox.

#### Scenario: Gateway by alias

- **GIVEN** a gateway with the alias `doup-proxy` listening on port 3128, & a sandbox created with it
- **WHEN** a container in the sandbox connects to `doup-proxy:3128`
- **THEN** the connection reaches the gateway

#### Scenario: Gateway's address on another sandbox

- **GIVEN** sandboxes `a` & `b`, both with the gateway
- **WHEN** a container in `a` connects to the gateway's address on `b`
- **THEN** the connection fails

### Requirement: A sandbox reports the gateway's network

A sandbox created with the gateway SHALL report the gateway's address on the sandbox's network together with the
network's prefix, eg: `172.18.0.2/16`. The networks of open sandboxes SHALL NOT overlap.

#### Scenario: Gateway network

- **WHEN** a sandbox is created with the gateway
- **THEN** it reports an address & prefix, the address is the gateway's on that sandbox, & every container in the
  sandbox gets an address inside the prefix

#### Scenario: No overlap

- **WHEN** two sandboxes are open at the same time
- **THEN** their reported prefixes don't overlap

### Requirement: A sandbox may be offline

A sandbox created without the gateway, & not direct, SHALL have no route anywhere, & SHALL report no gateway network.

#### Scenario: Offline sandbox

- **GIVEN** a sandbox created without the gateway & not direct
- **WHEN** a container in it connects to any address outside the sandbox
- **THEN** the connection fails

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

### Requirement: Closing a sandbox removes it

Closing a sandbox SHALL kill its running containers, whose calls then fail, & detach the gateway, which keeps running
for other sandboxes. Then it SHALL remove the sandbox's network. Afterwards, starting or running a container in it SHALL
fail with the "closed" error.

#### Scenario: Close with a running process

- **GIVEN** a sandbox with a started process
- **WHEN** the sandbox is closed
- **THEN** the process is killed & removed, waiting on it fails, & the gateway is still running

### Requirement: Containers drop every capability

Every container run from a description, the gateway & every container in a sandbox, SHALL run with no Linux capabilities
except those its description grants, & SHALL NOT be able to gain privileges, eg: through a setuid binary. Such a
container SHALL NOT be run privileged, & its description SHALL have no way to ask for that. A strategy's own helpers,
which no description runs, eg: the Docker strategy's reaper, are covered by that strategy's spec instead.

#### Scenario: No capabilities by default

- **WHEN** a container running as root reads its own effective capabilities
- **THEN** it has none

#### Scenario: Granted capability

- **WHEN** a container is described with the capability `CHOWN`
- **THEN** it has `CHOWN` & no other capability

#### Scenario: Setuid binary

- **GIVEN** a container running as a non-root user, with a setuid root binary in its image
- **WHEN** it runs that binary
- **THEN** the binary runs without root's privileges

### Requirement: Network capabilities can never be granted

A description granting `NET_RAW`, `NET_ADMIN` or `ALL` SHALL be rejected with an invalid description error. So no
container can send raw packets or change its own network addresses or routes.

#### Scenario: NET_RAW asked for

- **WHEN** a container is described with the capability `NET_RAW`
- **THEN** the call fails with an invalid description error naming `NET_RAW`, & nothing is created

#### Scenario: Raw socket

- **WHEN** a container in a sandbox opens a raw socket
- **THEN** it fails with a permission error

#### Scenario: Taking another network's address

- **GIVEN** sandboxes `a` & `b`, both with the gateway
- **WHEN** a container in `a` adds an address in `b`'s prefix to its own interface, or a route to `b`'s prefix
- **THEN** it fails with a permission error
