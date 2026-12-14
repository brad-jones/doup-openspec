# Proposal

## Why

The host drives two kinds of JSON-RPC peer: plugins
([ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)) & the proxy
([ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md)). Both call back into the host.
Their interfaces need a formal, machine-readable description, to document them & to generate bindings from
([ADR-0008](../../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md)).
[ADR-0007](../../../docs/decisions/0007-describe-the-plugin-interface-with-extended-openrpc.md) chose an extended
OpenRPC for this, & ADR-0009, ADR-0014 & ADR-0015 settled its details. The standard itself has not been written yet.
Nothing that describes or generates an interface can start until it is, so it comes first.

## What Changes

- A new project, `projects/doup_openrpc`, that holds the extended OpenRPC standard. It has no Go module yet; see Impact.
  It contains:
  - `README.md`: what the standard is & why it exists. Its status (release candidate). How it differs from OpenRPC
    1.4.1, in brief. How to write & validate a document. Where the bindings generator & the Go library will fit.
  - `SPEC.md`: a full, standalone fork of the [OpenRPC Specification 1.4.1](https://spec.open-rpc.org/). It keeps
    upstream's Apache-2.0 license & attribution, & lists every change from upstream in one section.
  - `spec.schema.json`: a JSON Schema (draft 2020-12) meta-schema that every valid document passes. It checks every rule
    that doesn't need references resolved or entries compared. SPEC.md lists the rules it doesn't check.
  - `examples/`: illustrative documents that pass the meta-schema:
    - a minimal document, in YAML;
    - a plugin-like interface with an import, an export & a notification, in YAML;
    - a classic petstore, in JSON, that also calls back into its client.
  - A check, run by `task test`, that:
    - compiles the meta-schema;
    - validates every example document;
    - validates every complete document embedded in SPEC.md & README.md;
    - checks that a set of invalid fixtures each fail for the expected reason.
- The standard's departures from OpenRPC 1.4.1. They are **additive**: nothing in OpenRPC 1.4.1 is removed, so the
  standard stays easy to merge back upstream.
  - **Version marker**: documents declare `openrpc: "2.0.0-rc1"`.
  - **YAML**: documents may be written in YAML (preferred) or JSON.
  - **Imports & exports**:
    - `exports` lists the methods the described component provides;
    - `imports` lists the methods its peer provides & the component calls;
    - `methods` is kept as an alias of `exports`. A document uses one or the other;
    - `imports` is optional, so a document shaped like an OpenRPC 1.x one only needs `methods`;
    - a method with no `result` is a notification, as in OpenRPC.
  - **Protocol**: an optional top-level `protocol` object declares the `transport` (`stdio` or `http`), the `framing`
    (`content-length`) & the `serialization` (`json`). The standard defines what each value means on the wire. Without
    `protocol`, a document is as in OpenRPC 1.4.1: its protocol is unspecified.
    - With `transport: stdio`, `framing` is required. `servers` keeps its OpenRPC meaning, but is ignored.
    - With `transport: http`, `framing` is absent, as HTTP delimits each message. The root `servers` must have at least
      one entry, which locates the server. `imports` must be absent or empty, as plain HTTP only lets the peer call the
      component.
    - A document may have `servers` without `protocol`.
  - **`_meta`**: reserved in every method's params, for protocol metadata, eg: W3C trace context. Only calls that pass
    params by name can carry it. `paramStructure` keeps all three of OpenRPC's values.
  - **JSON Schema 2020-12**: Schema Objects & the meta-schema use draft 2020-12 instead of draft-07.
  - Small fixes found while forking, eg: the component key pattern.
- ADR-0007 is rewritten in place to record the additive principle, `methods` as an alias, the kept `servers`, an
  optional `protocol` & the `2.0.0-rc1` version marker. ADR-0014 is rewritten in place to make `protocol` optional, add
  the `http` transport & require `framing` only with `stdio`. ADR-0009 is touched up to say its framing applies to
  `stdio`. ADR-0015 is corrected to say only calls that pass params by name carry `_meta`.
- **Out of scope**:
  - The bindings generator (`doup_bindgen`). It is a fast follow.
  - The Go library that parses & validates documents (ADR-0008). It comes with `doup_bindgen`, so its typed model is
    shaped by its first consumer.
  - The real proxy, ecosystem & platform interface documents. They are written with the proxy & plugin changes.
  - Transports other than `stdio` & `http`, & other framings & serializations. ADR-0014 adds them only when something
    needs them.
  - Imports over HTTP, eg: callbacks to the peer. They are added when something needs them.
  - Publishing the standard elsewhere, or renaming it.

## Capabilities

### New Capabilities

- `interface-description/document`: what an interface description document is. Covers its formats (YAML & JSON), version
  marker, root object, info, components, references, Schema Objects (JSON Schema 2020-12), specification extensions &
  validation against the published meta-schema.
- `interface-description/methods`: how a document describes methods in both directions. Covers imports, exports & the
  `methods` alias, notifications, method naming, param structure, the reserved `_meta` param, errors & examples.
- `interface-description/protocol`: the optional `protocol` object, the meaning of each allowed transport, framing &
  serialization on the wire, & how it relates to `servers`.

### Modified Capabilities

None.

## Impact

- **New project**: `projects/doup_openrpc`. It is documentation, a JSON Schema & examples only, with no `go.mod`, so it
  is not registered in `go.work`. The Go library is added later.
- **Taskfile**: a new `test:doup_openrpc` task, run as part of `task test:unit`.
- **New dev dependencies** (`package.json`): a JSON Schema 2020-12 validator & a YAML 1.2 parser, for the check script.
- **Licensing**: SPEC.md derives from Apache-2.0 text, so `projects/doup_openrpc` carries the Apache-2.0 license for it.
  The rest of the repo stays MIT.
- **ADRs**: ADR-0007 & ADR-0014 are rewritten in place, ADR-0009 touched up & ADR-0015 corrected (see above). The rest
  of the change applies them. No new ADR.
