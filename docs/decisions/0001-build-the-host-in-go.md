---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - tech-stack
---

# Build the doup host in Go

## Context and Problem Statement

doup has been built several times before, in Rust, Zig, Go (with WASI) and TypeScript on Bun (see
[the origin story](../origin-story.md#prior-art)). Each attempt taught us something about the language & ecosystem. For
this, hopefully final, version: what language should the host be built with?

## Decision Drivers

- Familiarity, the maintainer should be productive in it.
- A mature ecosystem, so we don't have to re-build the world.
- First class support for containers (see [ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)).
- Simple, fast cross compilation & reasonable build times (CI runners cost money).
- Longevity, the language & its toolchain must be around for years to come.

## Considered Options

- Rust
- Zig
- TypeScript on Bun
- Go

## Decision Outcome

Chosen option: "Go", because it satisfies every driver: it is familiar, mature, has the best container tooling (most of
which is itself written in Go), cross compiles trivially & isn't going anywhere.

### Consequences

- Good, because the Go modules from [doup-go](https://github.com/brad-jones/doup-go) (eg: doupconfig, doupgit,
  doupcontainer & doupproxy) can be reused, almost as is.
- Good, because garbage collection removes ownership concerns; doup's workload will not hit GC pause bottlenecks.
- Good, because CGO free builds cross compile to every target platform with no extra tooling.
- Neutral, because plugins are not tied to Go, see [ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md).

### Confirmation

The repo is a Go workspace (`go.work`) of modules under `projects/`, & every module builds with `CGO_ENABLED=0`.

## Pros and Cons of the Options

### Rust

The [original doup](https://github.com/brad-jones/doup), which works end to end.

- Good, because WASI support is best in class.
- Bad, because of slow compilation (especially on Windows), which is costly on CI runners.
- Bad, because cross compilation is convoluted, even with cargo-zigbuild.
- Bad, because of borrow checker friction.

### Zig

[doup-zig](https://github.com/brad-jones/doup-zig).

- Bad, because Zig is an unstable language, with few packages & many that need patching for newer Zig versions.
- Bad, because zwasm is missing features doup needs.

### TypeScript on Bun

[doup-bun](https://github.com/brad-jones/doup-bun), which is the basis for this version's architecture.

- Good, because it proved out the container + JSON-RPC plugin architecture.
- Bad, because of the risk of the runtime's future being decided by its owner, as happened with Deno.

### Go

- Good, because it is familiar, mature, container native & long lived.
- Good, because cross compilation is simple when CGO is disabled.
- Bad, because WASI P2/P3 support in Go is immature (wazero, wazy), but this no longer matters, see
  [ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md).
