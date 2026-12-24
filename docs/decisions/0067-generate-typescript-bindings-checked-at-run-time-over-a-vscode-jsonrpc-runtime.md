---
status: accepted
date: 2026-12-24
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - sdk
---

# Generate TypeScript bindings checked at run time, over a vscode-jsonrpc runtime

## Context and Problem Statement

`doup_bindgen` ([ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)) gets its second target, TypeScript,
for script plugins ([ADR-0010](0010-script-plugins-declare-dependencies-inline.md)). Its bindings must meet the same
`bindings/calls` & `bindings/types` specs as Go's, from the same target-neutral model
([ADR-0022](0022-map-json-schema-to-native-types-with-our-own-mapper.md)), over a per-language runtime
([ADR-0021](0021-generated-bindings-import-a-per-language-runtime-library.md)) wrapping `vscode-jsonrpc`. But TypeScript
types are erased at run time, so nothing checks a decoded value the way Go's `encoding/json` does, & `vscode-jsonrpc`
doesn't answer batches, malformed messages or a request for a notification method as the specs require. How should the
TypeScript bindings & runtime be shaped?

## Decision Drivers

- Values must be checked: a missing required param must be `-32602`, a malformed result an error, as in Go.
- A script plugin imports what it needs as one package, with no build step.
- The protocol behavior should be written & tested once, in the runtime, not in each generated module.
- Generated code should be thin & readable, & stay formatted as the repo's formatter wants.

## Considered Options

- Generated type descriptors, checked by the runtime, over `vscode-jsonrpc`'s star handlers & our own reader
- A generated check function per type
- Validating with the document's JSON Schema at run time
- Our own JSON-RPC implementation in TypeScript, without `vscode-jsonrpc`

## Decision Outcome

Chosen option: "Generated type descriptors, checked by the runtime, over `vscode-jsonrpc`'s star handlers & our own
reader".

- **One module per document**, `bindings.ts`: the types, a plain data `TypeDesc` per named type, the `Exports` &
  `Imports` handler interfaces, a method table per side, the document's JSON, clients, & `newComponent` & `newPeer`. It
  imports only the runtime & references its `GeneratedCodeVersion1` guard.
- **Wire names are member names**, so encoding is the checked value as JSON, with no renaming. Types take the `go`
  target's names, methods their lower camel form. A tagged union is a TypeScript discriminated union whose alternatives
  are the variant's record joined with its tag.
- **The runtime checks every value both ways** against the descriptors: received params & results as they are decoded, &
  sent params & results before they are encoded, naming the path to a mismatch.
- **The runtime is `@doup/jsonrpc`** (`projects/doup_jsonrpc_ts`), a Bun workspace package. It wraps `vscode-jsonrpc`'s
  message connection for id matching & framing on write, but reads frames itself, to answer parse errors, batches &
  invalid messages & keep the connection, & dispatches everything through one star request & one star notification
  handler, to answer unknown methods & kind mismatches, strip & propagate `_meta` (through `AsyncLocalStorage`) & map
  errors as the specs say.
- **The plugin SDK is `@doup/plugin`** (`projects/doup_plugin_ts`): `doup_plugin`'s three documents generated for
  TypeScript, plus `serve*` functions, logging & errors, as `doup_plugin` is for Go
  ([ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)).
- The output is written in one fixed layout that the repo's `dprint` leaves unchanged, as TypeScript has no standard
  formatter.

We rejected "A generated check function per type", because it generates much more code for the same behavior, & each fix
to the checks would be a generator change. "Validating with the document's JSON Schema", because every script would need
a validator library, & its errors & coverage wouldn't follow the model's subset. "Our own JSON-RPC implementation",
because it would contradict ADR-0008 for little gain: the gaps are closed at the edges, as the Go runtime closes
`jsonrpc2`'s.

### Consequences

- Good, because TypeScript handlers receive values that really have their declared types.
- Good, because the checks & the protocol fixes are written & unit tested once, in the runtime.
- Good, because generated modules are small: types, data & thin wrappers.
- Bad, because every message is checked at run time, a small CPU cost.
- Bad, because the runtime relies on `vscode-jsonrpc` internals staying as they are (star handlers, its message reader
  interface), which its tests pin.
- Neutral, because the two TypeScript packages join the Bun workspace & are tested with `bun test`, not Go's tooling.

### Confirmation

`projects/doup_jsonrpc_ts` has `bun test` units for every `bindings/calls` behavior & every type mapping row.
`projects/doup_bindgen` has a freshness test for its committed TypeScript fixtures, `bun test`s driving them, a `dprint
check` of them, & an end to end test of a Go peer calling a TypeScript component & back.

## More Information

Accepted as part of the `add-typescript-script-plugins` OpenSpec change (design D2 to D4), produced unattended by the
openspec-factory skill; it takes effect when that change merges. How script plugins get the SDK & run is
[ADR-0068](0068-run-typescript-script-plugins-with-bun-and-the-sdk-the-host-supplies.md).
