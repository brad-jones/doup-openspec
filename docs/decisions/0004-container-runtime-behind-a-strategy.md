---
status: accepted
date: 2026-12-13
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
- A `doup_container` abstraction using the strategy pattern

## Decision Outcome

Chosen option: "A `doup_container` abstraction using the strategy pattern", because it ships with the well understood
Docker daemon by default, while keeping a second implementation backed by goccy/go-linux possible.

### Consequences

- Good, because the rest of the host is decoupled from the container runtime.
- Good, because it builds on
  [doup-go's doup_container](https://github.com/brad-jones/doup-go/tree/master/projects/doup_container).
- Bad, because the abstraction must be kept to what every strategy can support.

## Pros and Cons of the Options

### Call the Docker daemon directly

- Good, because it is the simplest.
- Bad, because it locks doup into the Docker daemon.

### Use goccy/go-linux only

- Good, because it may remove the need for a daemon.
- Bad, because it is too new to bet doup on alone.
