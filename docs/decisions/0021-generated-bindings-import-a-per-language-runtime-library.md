---
status: accepted
date: 2026-12-14
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - sdk
---

# Generated bindings import a per-language runtime library

## Context and Problem Statement

`doup_bindgen` generates bindings from an extended OpenRPC document, wrapping an established JSON-RPC library in each
language ([ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)). Much of what the bindings must do is the
same for every document: the `content-length` framing ([ADR-0009](0009-use-content-length-framing.md)), rejecting
batches & malformed messages as SPEC.md requires, dispatching calls, carrying `_meta`
([ADR-0015](0015-carry-trace-context-in-a-reserved-meta-parameter.md)) & mapping errors. The wrapped libraries don't do
all of it the way SPEC.md wants: `sourcegraph/jsonrpc2` closes the connection on a batch or any message it can't
classify, & writes its `Meta` call option as a top-level `meta` member rather than `params._meta`. Where should that
shared, protocol level code live?

## Decision Drivers

- The tricky protocol behavior should be written & unit tested once per language, not once per generated package.
- A plugin should pull in as little as possible: not the generator, a YAML parser or a JSON Schema validator.
- Generated code should be thin & readable.
- Bindings must not silently pair with a runtime they weren't generated for.

## Considered Options

- Self-contained generated code
- A hand-written runtime library per language, which generated code imports
- A runtime inside `doup_bindgen`
- A runtime inside `doup_openrpc`

## Decision Outcome

Chosen option: "A hand-written runtime library per language, which generated code imports". For Go, that is
`projects/doup_jsonrpc`, wrapping `sourcegraph/jsonrpc2`.

- Generated code is thin: types, interfaces, a table of methods & the document's JSON. The runtime owns the framing, a
  stream guard, dispatch, `_meta` & errors.
- The runtime fixes the wrapped library's conformance gaps, eg: it answers batches & malformed messages with an error
  response & keeps the connection, where `jsonrpc2` would close it.
- Each target supports a subset of the protocol values the standard defines
  ([ADR-0014](0014-describe-the-protocol-in-a-top-level-object.md)), & the generator refuses a document that needs
  others. The `go` target supports `transport: stdio`, `framing: content-length` & `serialization: json`. No target
  supports `transport: http` yet.
- The runtime exports a version guard constant, eg: Go's `doupjsonrpc.GeneratedCodeVersion1`, which generated code
  references. Bindings & a runtime that don't match fail to build, rather than misbehave at run time.

### Consequences

- Good, because the protocol behavior is written once per language & unit tested directly, not only through generated
  code.
- Good, because a plugin only depends on the runtime & the wrapped JSON-RPC library.
- Good, because generated code stays small enough to read & review.
- Bad, because each new target needs a runtime as well as an emitter.
- Bad, because the runtime & the generator must be versioned together, which the version guard enforces.

### Confirmation

`projects/doup_jsonrpc` has unit tests for every `bindings/calls` behavior over `net.Pipe`, & `projects/doup_bindgen/
tests` drives generated bindings over that runtime. Generated Go code references `doupjsonrpc.GeneratedCodeVersion1`.

## Pros and Cons of the Options

### Self-contained generated code

- Good, because a generated package has no dependency on a doup module.
- Bad, because the stream guard, `_meta` & dispatch would be duplicated into every package, & tested only through
  generated code.

### A runtime inside `doup_bindgen`

- Good, because there is one fewer module.
- Bad, because every plugin would depend on the generator & its YAML & JSON Schema dependencies.

### A runtime inside `doup_openrpc`

- Good, because the standard & its runtime would live together.
- Bad, because every plugin would depend on the document loader.

## More Information

Recorded while planning the `add-doup-bindgen` OpenSpec change (design D5). The `http` transport is left out of every
target until something needs it, see the note in [ADR-0014](0014-describe-the-protocol-in-a-top-level-object.md). How
schemas become native types is [ADR-0022](0022-map-json-schema-to-native-types-with-our-own-mapper.md).
