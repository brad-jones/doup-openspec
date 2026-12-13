---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - plugins
  - architecture
---

# Plugins are OCI containers speaking JSON-RPC 2.0 over stdio

## Context and Problem Statement

doup is a dependency updater built around plugins (ecosystems, platforms, etc). Earlier versions ran plugins as WASM
components using WASI, defined with WIT. How should plugins be packaged, run & communicate with the host?

## Decision Drivers

- Plugins must be simple & easy to write, in any language.
- Plugins must be easy to build & distribute with standard tooling.
- Plugins must be isolated from the host & from each other.
- Plugins need to run containers & other tools, so a pure sandbox is not enough.

## Considered Options

- WASM components with WASI (P2/P3)
- OCI containers speaking gRPC
- OCI containers speaking JSON-RPC 2.0 over stdio

## Decision Outcome

Chosen option: "OCI containers speaking JSON-RPC 2.0 over stdio", because OCI images are ubiquitous & well understood,
and JSON-RPC is simple enough for any language to support easily. It is the architecture proven by
[doup-bun](https://github.com/brad-jones/doup-bun).

The interface is the OCI image plus the JSON-RPC messages; there is no rule about what language a plugin is written in.
Official doup plugins are written in Go, compiled to static binaries & shipped in `scratch` images.

### Consequences

- Good, because plugins can be built & published with off the shelf tooling, eg: `docker build/push`.
- Good, because plugins can be written in any language.
- Good, because `wkg` goes away; plugins are referenced by normal OCI image references.
- Bad, because the host needs a container runtime, see [ADR-0004](0004-container-runtime-behind-a-strategy.md).
- Bad, because WIT goes away too, so the plugin interface needs a new formal spec, see
  [ADR-0007](0007-describe-the-plugin-interface-with-extended-openrpc.md).

## Pros and Cons of the Options

### WASM components with WASI

- Good, because of a strong sandbox & a formal interface language (WIT).
- Bad, because WASI is still immature, especially outside of Rust; only Rust has truly native P3 support (via wit
  bindgen), so plugins are hard to write in other languages.
- Bad, because doup had to break out of the sandbox to run containers anyway, losing much of the benefit.

### OCI containers speaking gRPC

- Bad, because gRPC has traditionally been slower to gain broad language support than JSON-RPC, raising the barrier to
  entry.

### OCI containers speaking JSON-RPC 2.0 over stdio

- Good, because JSON-RPC is simple, with a low barrier to entry, & widely used (eg: MCP, LSP).
- Good, because OCI containers are ubiquitous, unlike WASM/WASI.
- Good, because it is already proven by doup-bun.
