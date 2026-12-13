---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - plugins
  - interface
---

# Describe the plugin interface with an extended OpenRPC

## Context and Problem Statement

WIT went away with WASI ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)). The JSON-RPC interface
between the host & plugins still needs a formal, machine readable spec, to document it & to generate bindings from. The
interface is bi-directional: the host calls plugin methods & plugins call back into host methods. What should the
interface be described with?

## Decision Drivers

- Must describe JSON-RPC methods, in both directions (host & guest).
- Must be readable by humans.
- Should have reasonable industry adoption & tooling.
- Should leave room for transport, framing & serialization details.

## Considered Options

- Keep using WIT
- [OpenRPC](https://www.open-rpc.org/)
- [AsyncAPI](https://www.asyncapi.com/)
- [Smithy](https://smithy.io/)
- [TypeSpec](https://typespec.io/)
- [Protobuf](https://protobuf.dev/)
- OpenRPC, extended

## Decision Outcome

Chosen option: "OpenRPC, extended", because OpenRPC fits JSON-RPC best of all the options, & its one big gap (no way to
describe bi-directional methods) can be fixed with small changes.

The changes are:

- YAML is allowed, & preferred, as humans read it better than JSON.
- The single `methods` list is replaced with `imports` (methods the host provides) & `exports` (methods the plugin
  provides), borrowing WIT's terminology.
- The rest is plain OpenRPC plus JSON Schema (`draft-2020-12`).

Initially the extended standard lives in `projects/doup_openrpc`. Later it may be proposed as a new OpenRPC version or
published as an alternative standard.

### Consequences

- Good, because the host & guest sides are described in one document.
- Good, because it builds on the OpenRPC spec, which is still maintained.
- Bad, because it is no longer plain OpenRPC; existing OpenRPC tooling won't understand it, so we must build our own
  (see [ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)).

## Pros and Cons of the Options

### Keep using WIT

- Bad, because it feels clunky & confusing; people would assume WASI is still used.

### OpenRPC

- Good, because it is designed for JSON-RPC & was used by doup-bun.
- Bad, because adoption is limited; MCP & LSP, the most popular JSON-RPC protocols, don't use it.
- Bad, because most of its repos & tooling appear unmaintained.
- Bad, because it can't describe bi-directional methods; doup-bun used tags as a workaround.

### AsyncAPI

- Good, because channels can describe both the host & guest sides.
- Bad, because it is geared around events, not RPC.
- Bad, because it needs two documents, one for the host & one for the guest.

### Smithy

- Neutral, because protocol traits might be useful, but there is no JSON-RPC support.

### TypeSpec

- Bad, because it has no real JSON-RPC support, see
  [microsoft/typespec#3257](https://github.com/microsoft/typespec/discussions/3257).

### Protobuf

- Bad, because nothing targets JSON-RPC; it would need custom tooling.

## More Information

How a document describes its transport, serialization & message framing is decided in
[ADR-0014](0014-describe-the-protocol-in-a-top-level-object.md), & the `_meta` member reserved in every method's params
in [ADR-0015](0015-carry-trace-context-in-a-reserved-meta-parameter.md). See
[the origin story](../origin-story.md#openrpc-with-tweaks) for the draft example.
