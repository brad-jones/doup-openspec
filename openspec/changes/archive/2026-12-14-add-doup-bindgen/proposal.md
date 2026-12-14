# Proposal

## Why

The extended OpenRPC standard now exists (`projects/doup_openrpc`, archived change `add-doup-openrpc`). Nothing can use
it yet. There is no Go code that reads a document & checks every rule. The meta-schema alone misses the rules SPEC.md
lists as unchecked. There is also no way to turn a document into code.
[ADR-0008](../../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md) chose our own generator,
`doup_bindgen`, built on a Go library in `doup_openrpc`. Every later change that talks JSON-RPC needs both: the
container-driving host, the proxy, the ecosystem & platform plugins & the plugin SDKs. So this change comes next. It
delivers the Go target first, as ADR-0008 orders it.

## What Changes

- **A Go library in `projects/doup_openrpc`** that loads a document from YAML or JSON & checks every rule. That covers
  the meta-schema & every rule in SPEC.md's "Rules the Meta-Schema Doesn't Check":
  - references resolve;
  - YAML maps onto JSON & keys are unique;
  - names & codes are unique;
  - params are in order;
  - example params match the method's params;
  - referenced objects follow the rules of the object they stand for.

  It reports every problem, each with a JSON pointer & a line & column. It gives a normalized, typed view of the
  document: `methods` read as `exports`, references resolved & defaults applied. It also keeps the document as JSON, for
  `rpc.discover`. It reuses the project's `testdata/`, so the `unchecked/` fixtures, which pass the meta-schema, now
  fail to load.
- **A new runtime module, `projects/doup_jsonrpc`**, which generated Go bindings import. It wraps an established
  JSON-RPC library in a bidirectional connection that speaks SPEC.md's `stdio` + `content-length` + `json` protocol:
  - it rejects batches & malformed messages with the right JSON-RPC errors, rather than dropping the connection;
  - it carries the `_meta` param;
  - it handles calls concurrently;
  - calls still pending when the connection ends fail.
- **A new executable project, `projects/doup_bindgen`**, that generates bindings from a valid document. It has one
  target, `go`, & cross-compiles for every supported platform. From one document it generates both sides of the
  interface:
  - the **component** side implements the exports & gets a typed client for the imports;
  - the **peer** side implements the imports & gets a typed client for the exports.

  Schemas become native types through our own mapper, over a documented subset of JSON Schema 2020-12. A schema outside
  the subset becomes a raw JSON value, with a warning. The generator refuses a document that is invalid, that has no
  `protocol`, or whose protocol the target doesn't support, eg: `transport: http`. Its output is formatted &
  deterministic, & answers `rpc.discover` with the document it was generated from.
- **ADRs**:
  - a new one for generated bindings importing a per-language runtime library;
  - a new one for mapping JSON Schema to native types with our own mapper, falling back to raw JSON;
  - ADR-0014 amended in place: a generator target may support only some protocol values, & refuses documents that need
    others;
  - ADR-0008 touched up to link both new ADRs.
- **Out of scope**:
  - TypeScript & Python targets. Each is its own later change, reusing the library & the generator's target-neutral
    core.
  - The `http` transport in any target. It is deferred until something needs it, see the ADR-0014 amendment.
  - The real proxy, ecosystem & platform documents, & the bindings generated from them. They come with those changes.
  - SDK features beyond the bindings, eg: a slog handler that sends `host.log`
    ([ADR-0012](../../../docs/decisions/0012-plugins-log-through-a-host-log-notification.md)). Also out: turning the
    host's OpenTelemetry spans into `_meta` trace context
    ([ADR-0015](../../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md)). The bindings only
    carry `_meta`; filling & reading it belongs to the SDK & host changes.
  - References to other documents, files or URLs. The loader resolves references within the document, & the
    meta-schema's & JSON Schema's own URIs, but fetches nothing.
  - Checking values against their schemas at run time. The bindings decode & encode typed values only.
  - Any change to the standard itself (SPEC.md, the meta-schema or the `interface-description/*` specs).

## Capabilities

### New Capabilities

- `interface-description/loading`: loading a document & checking it against every rule of the standard. Covers formats,
  problem reporting, resolving references, the normalized view & the document as JSON.
- `bindings/generator`: the bindings generator as a tool. Covers its input, targets, protocol support, output,
  identifiers, warnings, determinism & exit status.
- `bindings/types`: how a document's schemas become native types in generated bindings. Covers naming, the supported
  subset of JSON Schema, optional & nullable values, & the raw JSON fallback.
- `bindings/calls`: how generated bindings behave on a connection. Covers both sides, typed calls & handlers,
  notifications, errors, param structures, `_meta`, concurrency, malformed messages, batches, the end of a connection &
  `rpc.discover`.

### Modified Capabilities

None. The `interface-description/*` requirements are unchanged; the loader implements them.

## Impact

- **New Go modules**, each registered in `go.work`:
  - `projects/doup_openrpc`, a library with a `gen/` holding an embeddable copy of `spec.schema.json`;
  - `projects/doup_jsonrpc`, a library;
  - `projects/doup_bindgen`, a library with an executable;
  - `projects/doup_bindgen/tests`, end to end tests with bindings generated from fixture documents.
- **New Go dependencies**:
  - `github.com/sourcegraph/jsonrpc2`, in `doup_jsonrpc`;
  - `santhosh-tekuri/jsonschema/v6` & `go.yaml.in/yaml/v4`, already used by `doup_config`, in `doup_openrpc`.
- **Taskfile**: new `generate:doup_openrpc`, `generate:doup_bindgen` & `build:doup_bindgen` tasks, with
  `build:doup_bindgen` registered in `build`.
- **`projects/doup_openrpc`**: the README's layout, validation & "what comes next" sections are updated. The
  `unchecked/` fixtures gain an `# expect:` line for the Go tests, & new fixtures cover the unchecked rules no fixture
  covers yet. The Bun check is unchanged.
- **ADRs**: two new ADRs, ADR-0014 amended in place & ADR-0008 touched up, plus the index in `docs/decisions/README.md`.
