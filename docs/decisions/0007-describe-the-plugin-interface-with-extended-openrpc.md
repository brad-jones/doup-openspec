---
status: accepted
date: 2026-12-14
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

The extension is **additive**: nothing in OpenRPC 1.4.1 is removed, so the extended standard stays easy to merge back
upstream. The changes are:

- YAML is allowed, & preferred, as humans read it better than JSON.
- `imports` (methods the peer provides & the described component calls, eg: the host's methods in a plugin's document) &
  `exports` (methods the described component provides) are added, borrowing WIT's terminology. `methods` is kept as an
  alias of `exports`. A document uses one or the other, & `imports` is optional, so a document shaped like an OpenRPC
  1.x one only needs `methods`.
- `servers` is kept, with its OpenRPC meaning, for transports that reach a server by URL (eg: JSON-RPC over HTTP). How
  messages travel may be described by an optional `protocol` object, see
  [ADR-0014](0014-describe-the-protocol-in-a-top-level-object.md). Without one, a document's protocol is unspecified, as
  in OpenRPC 1.x.
- Schema Objects are JSON Schema `draft-2020-12`, rather than OpenRPC 1.x's draft-07.
- Documents declare `openrpc: "2.0.0-rc1"`, see [the version marker](#the-version-marker).

The rest is plain OpenRPC. Initially the extended standard lives in `projects/doup_openrpc`. Later it may be proposed as
a new OpenRPC version or published as an alternative standard.

#### The version marker

Every OpenRPC document declares the version of the standard it uses in its `openrpc` field. The options were:

- `openrpc: "2.0.0"`, as drafted in the [origin story](../origin-story.md#openrpc-with-tweaks);
- `openrpc: "2.0.0-draft.N"`;
- `openrpc: "2.0.0-rc1"`;
- a new field & name for the standard.

Chosen: `openrpc: "2.0.0-rc1"`. The major version marks the break from OpenRPC 1.x. The pre-release tag says the
standard is not final & leaves `2.0.0` free. Plain `2.0.0` would claim a final version while the standard still changes,
& could clash with a future upstream 2.0.0. A new name isn't decided yet.

- Only that exact value is valid. A document declaring any other value, including any OpenRPC 1.x version, is invalid.
- Any change to the standard before it is final moves the marker to the next release candidate (`2.0.0-rc2`, ...).

### Consequences

- Good, because the host & guest sides are described in one document.
- Good, because it builds on the OpenRPC spec, which is still maintained.
- Good, because nothing is removed from OpenRPC 1.4.1, so the extension could be proposed upstream as is.
- Good, because OpenRPC 1.x tools reject extended documents (their `openrpc` pattern only matches `1.x`) rather than
  misreading them.
- Bad, because it is no longer plain OpenRPC; existing OpenRPC tooling won't understand it, so we must build our own
  (see [ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)).
- Bad, because if upstream OpenRPC publishes a 2.0, the two may be confused until this standard is renamed.
- Neutral, because semver orders `rc10` before `rc2`. Tools match the marker exactly, so the order doesn't matter.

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
[the origin story](../origin-story.md#openrpc-with-tweaks) for the draft example. The standard itself, with every change
from OpenRPC 1.4.1, is `projects/doup_openrpc/SPEC.md`.
