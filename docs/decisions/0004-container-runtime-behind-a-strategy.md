---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - plugins
  - architecture
---

# Run containers through a pluggable runtime strategy

## Context and Problem Statement

Plugins are OCI containers ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)), so the host must run
them. The Docker daemon is the obvious choice, but [goccy/go-linux](https://github.com/goccy/go-linux) opens up
interesting possibilities (eg: running Linux sandboxes without a daemon). It is too early to bet doup on it alone. How
should the host run containers?

## Decision Drivers

- Must work with the standard Docker daemon today.
- Must leave room to adopt alternative runtimes, such as goccy/go-linux, without rewriting the host.

## Considered Options

- Call the Docker daemon directly
- Use goccy/go-linux only
- A `doup_sandbox` abstraction using the strategy pattern

## Decision Outcome

Chosen option: "A `doup_sandbox` abstraction using the strategy pattern", because it ships with the well understood
Docker daemon by default, while keeping a second implementation backed by goccy/go-linux possible.

Its API is **intent based**: callers say what they want, never how. They don't get docker ids, networks or types. A
runtime, opened with a strategy, starts at most one **gateway** (doup's proxy, the only container with a route out, bar
those in direct sandboxes). It creates a **sandbox** per plugin, an isolated network that only the gateway can be
reached from. In a sandbox, a container is either **started** (a long running plugin, its stdio attached) or **run** to
completion (a tool). The strategy interface is internal: a front end shared by every strategy does validation, hardening
policy, tracing & runs to completion, so a strategy only implements primitives.

A sandbox may instead be created **direct**, for when the bot admin disables the proxy: it has a route out of its own &
no gateway. It stays apart from every other sandbox, & its containers drop their capabilities as in any other sandbox.

### Consequences

- Good, because the rest of the host is decoupled from the container runtime.
- Good, because it builds on
  [doup-go's doup_container](https://github.com/brad-jones/doup-go/tree/master/projects/doup_container), reshaped for
  [ADR-0006](0006-share-one-proxy-across-plugins.md)'s one shared proxy: doup-go gave each sandbox a gateway of its own.
- Bad, because the abstraction must be kept to what every strategy can support.

## Pros and Cons of the Options

### Call the Docker daemon directly

- Good, because it is the simplest.
- Bad, because it locks doup into the Docker daemon.

### Use goccy/go-linux only

- Good, because it may remove the need for a daemon.
- Bad, because it is too new to bet doup on alone.

## More Information

Amended while planning the `add-doup-sandbox` OpenSpec change (see its `design.md`): the abstraction was first named
`doup_container`. It became `doup_sandbox`, with the intent based API above, because most of what it does is isolate
plugins rather than merely run containers.

Amended again while planning the `add-doup-host` OpenSpec change (see its `design.md`, D12 & D13): the gateway was the
only container with a route out. Direct sandboxes were added so plugins can still reach the network when the bot admin
disables the proxy, without sharing one network, which would let them reach each other.
