# Design

## Context

See proposal.md (Why). The relevant decisions are already accepted:

- [ADR-0007](../../../docs/decisions/0007-describe-the-plugin-interface-with-extended-openrpc.md): the extended OpenRPC
  standard, written down in `projects/doup_openrpc/SPEC.md` & `spec.schema.json`. These are frozen for this change.
- [ADR-0008](../../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md): `doup_bindgen`, a Go
  generator built on a Go library in `doup_openrpc`, with Go bindings wrapping `sourcegraph/jsonrpc2`.
- [ADR-0009](../../../docs/decisions/0009-use-content-length-framing.md) &
  [ADR-0014](../../../docs/decisions/0014-describe-the-protocol-in-a-top-level-object.md): `stdio` + `content-length` +
  `json`.
- [ADR-0015](../../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md): `_meta` in params, which
  "the bindings generator adds".

What exists today:

- `projects/doup_openrpc` has no `go.mod`. Its `testdata/{valid,invalid,unchecked}` fixtures were built for the Go
  library to reuse (archived design D1). `invalid/` fixtures carry `# expect: <pointer>` (& sometimes `# keyword:`)
  lines. `unchecked/` fixtures carry nothing, as the Bun check only needs them to pass the meta-schema.
- `doup_config` already validates with `santhosh-tekuri/jsonschema/v6` & parses YAML with `go.yaml.in/yaml/v4`.
- There is no prior art for the generator. doup-bun hand-wrote its JSON-RPC code, & doup-go's bindings were WIT.

`sourcegraph/jsonrpc2` v0.2.5 (checked against its source) gives request/response matching, `AsyncHandler`,
`DisconnectNotify` & a Content-Length codec. It doesn't meet SPEC.md in these ways:

- On a batch, or any message it can't classify (eg: `{}` or a non-string `method`), `ReadObject` fails & the connection
  is **closed**. SPEC.md wants a `-32600`/`-32700` error response with a `null` id, & the connection kept.
- Its `Meta` call option writes a top-level `meta` member, not `params._meta`.

## Goals / Non-Goals

**Goals:**

- The generator's core is target-neutral, so the TypeScript & Python targets only add an emitter & a runtime each.
- The generated Go code is thin & readable. The tricky protocol behavior lives in one hand-written, unit-tested runtime.
- Every scenario in the four new specs is covered by a test. The `interface-description/*` scenarios that the
  meta-schema can't check are covered by Go tests too.

**Non-Goals:**

- Making the generated Go API stable for code outside this repo. It may change freely until the first plugin depends on
  it.
- Speed. Documents are small, & generation runs at build time.
- A `--check` / dry-run mode. The freshness test (D9) & Task's `sources`/`generates` cover staleness.

## Decisions

### D1. Modules & how they depend on each other

```text
projects/doup_openrpc      library: Load, Document, Problem      ← santhosh-tekuri/jsonschema, go.yaml.in/yaml
projects/doup_jsonrpc      library: the runtime of Go bindings   ← sourcegraph/jsonrpc2
projects/doup_bindgen      library + cmd/: the generator         ← doup_openrpc (replace ../doup_openrpc)
projects/doup_bindgen/tests  end to end tests & generated fixture packages
                                                                 ← doup_bindgen, doup_openrpc, doup_jsonrpc (replaces)
```

- The generator does **not** depend on the runtime. Generated code imports the runtime, so only the tests module (&
  later, plugins & the host) needs both.
- `doup_bindgen` is a **library with an executable**, not an executable only. The tests module calls its `Generate`
  directly, eg: for the freshness test (D9), without building a binary. `cmd/main.go` stays a thin flag parser.
- `doup_jsonrpc` is its own module, rather than part of `doup_bindgen`. That way a plugin only pulls in the runtime &
  `jsonrpc2`, not the generator, the YAML parser or the JSON Schema validator.

Alternatives:

- Put the runtime in `doup_openrpc`. Rejected, as plugins would then depend on the document loader.
- Make generated code self-contained. Rejected by the user in planning, see D4.

### D2. Loading: one YAML node tree for both formats

`doup_openrpc` parses both formats into a `yaml.Node` tree. It never decodes straight into `any`, because the tree:

- gives every value's line & column, so each problem gets both;
- shows duplicate keys, which decoding into a map silently drops;
- shows non-string keys, eg: `true:`, by their tag.

A `.json` file is first checked with `encoding/json`'s `json.Valid`. That keeps JSON strict, even though YAML 1.2 is a
superset of it. Scalars become JSON values. Numbers keep their literal text (`json.Number`), so nothing is rounded.
While the tree is converted, the loader builds a JSON pointer → position index for reporting.

The document's JSON form (spec "The document as JSON") is encoded from the tree, keeping key order as written, so it is
deterministic.

Alternative: `encoding/json` for JSON & YAML only for YAML. Rejected: there would be two code paths, & JSON would have
no positions or duplicate-key detection.

### D3. Checking: meta-schema first, then the rules it can't check

1. **Meta-schema.** The meta-schema is compiled once with `santhosh-tekuri/jsonschema/v6`, as draft 2020-12, from an
   embedded copy (D4). The compiler's loader knows only two URIs: the meta-schema's `$id` & the 2020-12 meta-schema,
   which the library ships. Every other URL fails, so nothing is fetched. Each leaf `ValidationError` becomes a
   `Problem` at its instance location.
2. **The other rules**, as Go checks over the tree, one per bullet of SPEC.md's "Rules the Meta-Schema Doesn't Check".
   They run even when step 1 found problems, so a document gets every problem at once. A check skips any part of the
   tree too malformed for it to read.
3. **Reference Objects** are resolved as JSON pointers into the document. A `$ref` that isn't a local fragment is
   reported as unsupported, as nothing is fetched. Once resolved, the target is validated against the meta-schema's
   `$defs` entry for the kind of object the reference stands for, eg: `$defs/errorObject`. The place-dependent rules
   then run on it, eg: no example `result` for a notification. Reference cycles are detected & reported.
4. **Schema `$ref`s** are checked by the JSON Schema library itself. The document is added to a second compiler as a
   resource, with any root `$schema` removed, as it names our meta-schema & not a dialect. Every Schema Object location
   is then compiled, eg: `doc#/components/schemas/Dependency`. That gives `$id`, `$anchor` & `$ref` their exact JSON
   Schema meaning. A compile error becomes a problem at the `$ref`. The same no-network loader applies, so an
   `rpc.discover` result's `$ref` to the meta-schema's `$id` resolves offline.

Each problem has a `Pointer`, `Line`, `Column` & `Message`. The message names the rule it breaks, eg: "method names must
be unique within exports; first declared at /exports/0/name". A problem at a member that is missing, eg: `/info/title`,
gets the position of its nearest existing parent. `Load` returns `*InvalidDocumentError` listing every problem, sorted
by position.

Public API (in `lib.go`), as a sketch:

```go
doc, err := doupopenrpc.Load("plugin.openrpc.yaml") // or Parse(data, doupopenrpc.YAML, name)
var invalid *doupopenrpc.InvalidDocumentError        // errors.As → invalid.Problems
doc.Protocol                                         // *Protocol, nil when absent
doc.Exports(), doc.Imports()                         // []*Method, normalized: refs resolved, defaults applied
doc.Components.Schemas                               // ordered map of *Schema
doc.JSON()                                           // the document as JSON, key order kept
```

Every `*Method`, `*ContentDescriptor` & `*Schema` keeps the JSON pointer it was read from. A resolved reference keeps
the referring location, so generator warnings point at where the author wrote it. A `*Schema` keeps the raw JSON-Schema
value, plus a `Resolve()` that follows `$ref` to another `*Schema`. Interpreting keywords is left to the generator (D6).

### D4. The meta-schema is embedded from a generated copy in `gen/`

`go:embed` can't reach a parent directory, so `src/` can't embed `projects/doup_openrpc/spec.schema.json`. A new
`generate:doup_openrpc` task runs `projects/doup_openrpc/scripts/generate.ts` (a Crust script). The script writes
`gen/metaschema/spec.schema.json` (a byte copy) & `gen/metaschema/metaschema.go`, which carries the `// Code generated
... DO NOT EDIT.` header & `//go:embed`s the copy. A unit test in `src/` fails if the copy differs from the project's
`spec.schema.json`, & says to run the task.

Alternatives:

- `//go:embed` in `lib.go`. Rejected, as `lib.go` must only hold re-exports.
- Move `spec.schema.json` into `src/`. Rejected, as it would change the published `$id` & every link in SPEC.md, the
  README & the examples.

The copy is Apache-2.0 like its source. The README's licensing section says so.

### D5. A hand-written runtime, `doup_jsonrpc` (→ ADR-0021)

Generated code declares a table of methods & delegates everything else to the runtime. The runtime is built on
`sourcegraph/jsonrpc2`'s `Conn`, for request/response matching, & `AsyncHandler`, for concurrency, with its own pieces
around them:

- **Its own `ObjectStream`**, rather than `VSCodeObjectCodec`. It implements SPEC.md's `content-length` framing exactly:
  - it writes `Content-Length: N\r\n\r\n` & ignores other header fields;
  - a missing or invalid length, or EOF inside a message, is a protocol error that ends the connection.

  Each message's content is read as raw bytes & **guarded** before `jsonrpc2` sees it:
  - content that isn't JSON gets `-32700`;
  - an array (a batch) gets `-32600`;
  - an object that is neither a well-formed request/notification nor a response gets `-32600`.

  Each of these is written straight back with a `null` id, & the stream reads on. The stream's writes share one mutex,
  so these answers never interleave with `Conn`'s.
- **A dispatcher** built from the generated method table, where each method has a name, a kind (request or
  notification), a param structure, ordered param names, required param names & a decode-and-call closure. For each call
  it:
  1. checks the method exists (`-32601`) & the call's kind matches (`-32600`);
  2. splits `_meta` out of by-name params & puts it in the handler's `context.Context`;
  3. turns positional params into an object keyed by param name, so generated decoding has one path;
  4. checks required params are present (`-32602`);
  5. calls the closure, which returns `-32602` when decoding fails;
  6. maps the handler's error to a response: a `*doupjsonrpc.Error` as is, anything else as `-32603` with its text.

  A notification is never answered, & its handler's error goes to an error hook (`WithErrorHandler`, which writes to
  stderr by default).
- **`_meta`**: `doupjsonrpc.Meta` holds `Traceparent`, `Tracestate` & any other members.
  - `MetaFrom(ctx)` reads it, & `WithMeta(ctx, m)` sets it on outgoing calls.
  - A handler's ctx already carries the incoming `Meta`, so calls made with it carry the same trace context by default.
  - Only `traceparent` & `tracestate` are carried on. Unknown members are not.
  - Outgoing by-name params are encoded, then `_meta` is merged into the object. Positional calls never carry it.
- **Calls**: `Call(ctx, method, params, result)` & `Notify(ctx, method, params)`. A method with no params sends no
  `params` member, unless it has `_meta`. Cancelling `ctx` abandons the wait, & `jsonrpc2` drops the late response.
- **Lifetime**: `Done()`, `Err()` (the reason the connection ended) & `Close()`.
  - Handler contexts are cancelled when the connection ends.
  - Pending calls fail with `ErrClosed`, wrapping the reason.
  - `Stdio()` gives the process's stdin & stdout as one stream, for the component side. The runtime never writes to
    stdout otherwise.
- **`rpc.discover`**: when the generated table says the document exports it, the dispatcher answers it from the embedded
  document JSON.
- **Errors**: `*doupjsonrpc.Error{Code, Message, Data}`. Its `Is` matches on `Code`, so `errors.Is(err,
  plugin.ErrInvalidWorkspace)` works on the caller's side. `WithData(v)` returns a copy that carries data.
- **Version guard**: the runtime exports `const GeneratedCodeVersion1 = true`, & generated code references it. Bindings
  & a runtime that don't match then fail to build, rather than misbehave at run time.

The protocol values each target supports, & `http` being left out for now, are part of ADR-0021. A note in ADR-0014's
More Information links to it.

Alternatives:

- **Self-contained generated code.** Rejected in planning: the stream guard, `_meta` & dispatch would be duplicated into
  every package & tested only through generated code.
- **Use `VSCodeObjectCodec` & recover from read errors.** Rejected: `Conn` closes itself on the first read error, so it
  can't be recovered from.
- **Write our own `Conn` too.** Rejected: matching, async handling & cancellation are what ADR-0008 chose an established
  library for.

### D6. Generator: loader → target-neutral model → emitter (→ ADR-0022 for the type mapping)

The generator works in three steps:

1. `doupopenrpc.Load`.
2. **Model**: a target-neutral model of the interface:
   - methods per direction, each with its kind, param structure, params, result & errors;
   - a graph of types: scalar, list, map, record, string enum, any, raw JSON, nullable & named.

   Names are kept as **word lists**, eg: `["host", "log"]`, & each target joins them its own way. The model applies the
   mapping rules of `bindings/types`. It records a warning, with its JSON pointer, for every raw JSON fallback. Inline
   types are named by where they are used, & cycles are found here.
3. **Emitter** (`go`): `text/template` templates, embedded in `src/`, rendered & then run through `go/format`. Each
   emitter has its own identifier rules, eg: Go's initialisms, & reserved names, eg: `Exports`, `Imports`, `NewPeer` &
   `NewComponent`. A collision fails generation, naming both sources.

The TypeScript & Python targets will reuse steps 1 & 2 & add an emitter & a runtime.

Alternatives:

- Build Go code with `go/ast` or `dave/jennifer`. Rejected: it is Go-only, & templates carry over to TS & Python.
- Use `omissis/go-jsonschema` for types. Rejected: it expects standalone schema files with `#/$defs/...` refs, has no
  `oneOf`/`anyOf`, generates validation code, & would leave TS & Python needing a different approach anyway. See
  ADR-0022.

### D7. The type mapping for Go

| Schema                                             | Go type                                                 |
| -------------------------------------------------- | ------------------------------------------------------- |
| `string` / `integer` / `number` / `boolean`        | `string` / `int64` / `float64` / `bool`                 |
| `[T, "null"]`, or `anyOf`/`oneOf` of `T` & `null`  | `*T` (a slice or map stays as is, `nil` meaning `null`) |
| `array` of `T`                                     | `[]T` (`[]any` without `items`)                         |
| object with `properties`                           | `struct`: required → `T`, optional → `*T` + `omitempty` |
| object without `properties`                        | `map[string]T` (`map[string]any` by default)            |
| all-string `enum` / `const`                        | `type X string` + one `const` per value                 |
| any other `enum` / `const` with a single JSON type | that scalar type                                        |
| `$ref` to a schema component                       | the component's named type                              |
| `allOf` of exactly one schema                      | that schema                                             |
| `true` / `{}`                                      | `any`                                                   |
| anything in "Schemas outside the supported subset" | `json.RawMessage`, with a warning                       |

Optional slices & maps use `omitempty` without a pointer, so "no value" is `nil`. A struct field whose type leads back
to its own struct through required, non-pointer fields becomes a pointer, so the type is finite. Inline names follow
`bindings/types`. Each method also gets a `<Method>Params` struct, & `Import`/`Export` prefixes when a name is used in
both directions.

### D8. What the Go target emits

These are fixed file names, so hand-written files can sit beside them:

- `bindings_types.go`: the schema types & enum constants.
- `bindings_methods.go`:
  - the `Exports` & `Imports` interfaces. Each method takes a `ctx`, plus a `<Method>Params` when it has params, &
    returns `(Result, error)`, or `error` for a notification;
  - the declared errors as `var Err<Name> = &doupjsonrpc.Error{...}`. A component's errors are named after its key, &
    inline ones `Err<Method><Code>`;
  - the method tables.
- `bindings_component.go`:
  - `NewComponent(stream, func(Imports) Exports, ...doupjsonrpc.Option) *doupjsonrpc.Conn`;
  - an unexported client that implements `Imports`.
- `bindings_peer.go`:
  - `NewPeer(stream, func(*ExportsClient) Imports, ...) *doupjsonrpc.Conn`;
  - `ExportsClient`, which implements `Exports` & adds `Discover(ctx) (json.RawMessage, error)` when the document
    exports `rpc.discover`.
- `bindings_document.go`: the document's JSON as a string constant.

The `Exports` & `Imports` interfaces serve both as the handlers one side implements & the clients the other side calls,
so a test can fake either side with a plain struct. Implementing them is what makes a missing handler a build error.
`rpc.discover` is left out of `Exports`, as the runtime answers it from `bindings_document.go`.

A plugin then reads:

```go
conn := plugin.NewComponent(doupjsonrpc.Stdio(), func(host plugin.Imports) plugin.Exports {
    return &ecosystem{host: host}
})
<-conn.Done()
```

The CLI is `doup_bindgen --target go --out <dir> [--package <name>] <document>`. It uses the standard library's `flag`,
as its only users are Taskfiles & `go generate`, & `flag`'s usage errors already exit with status 2. The header is `//
Code generated by doup_bindgen from <document>. DO NOT EDIT.`, where the document's path is relative to `--out`.

Alternative: cobra & fang, as the doup CLI uses
([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)). Rejected for now: polish matters less
for a build tool with three flags. It can move to cobra if it grows subcommands.

### D9. Tests

- **`doup_openrpc/src` (unit)**:
  - every `examples/` & `testdata/valid/` file loads;
  - every `testdata/invalid/` & `testdata/unchecked/` file fails with a problem at or under its `# expect:` pointer.
    `unchecked/` fixtures gain that line. The `# keyword:` line is Ajv's & is not compared;
  - inline cases cover what a YAML fixture can't: a JSON duplicate key, a comment in `.json`, a bad extension,
    positions, several problems at once, external refs, the meta-schema `$id` ref, the JSON form & the normalized view;
  - the embedded meta-schema copy is fresh (D4).
- **`doup_jsonrpc/src` (unit)**: every `bindings/calls` behavior, over `net.Pipe`, with hand-built method tables:
  - framing: exact bytes, extra headers & broken framing;
  - bad content: batches, parse errors & bad shapes;
  - dispatch: kinds, unknown methods, invalid params & error mapping;
  - params: `_meta` in & out, positional & either;
  - concurrency with callbacks, cancellation, the end of a connection & `rpc.discover`.
- **`doup_bindgen/src` (unit)**:
  - identifier derivation & initialisms, & package names;
  - the type mapping (D7) on model types, inline naming & the `Import`/`Export` prefixes;
  - collisions & cycles;
  - refusing documents without a protocol or with `http`, & warnings.
- **`doup_bindgen/tests` (integration & e2e)**, on packages generated from fixture documents & committed under
  `tests/gen/<name>/` (D10). The fixtures are the standard's `plugin.openrpc.yaml`, a types fixture covering every row
  of D7, & a calls fixture: by-position, either, `ping` both ways, declared errors & notifications. They cover:
  - **freshness**: regenerating each fixture into a temp dir is byte-identical to the committed copy, which also shows
    the output is deterministic;
  - **component ↔ peer** over `net.Pipe`, for each `bindings/calls` scenario;
  - **round trips** of example values (`bindings/types`);
  - **a subprocess component** (`tests/cmd/fixtureplugin`), built & driven over real stdio. It writes noise to stderr, &
    the test checks stdout holds only frames;
  - **the CLI binary**: exit codes, an unknown target, invalid & `http` documents writing nothing, a warning on stderr,
    & a hand-written file left alone;
  - **a missing handler**: `go build -tags missinghandler` of a fixture file must fail.

### D10. Tasks & generated fixtures

- **`generate:doup_openrpc`**: `sources` is `spec.schema.json` & the script, & `generates` is `gen/**`.
- **`generate:doup_bindgen`**: uses Task's `for:` over the fixture list, running `go run ./projects/doup_bindgen/cmd`
  for each into `projects/doup_bindgen/tests/gen/<name>`. Its `sources` are the generator's & loader's Go files & the
  fixture documents. It depends on `generate:doup_openrpc`.
- **`build:doup_bindgen`**: depends on `generate:doup_openrpc`, & uses `for:` over the six `GOOS`/`GOARCH` pairs with
  `CGO_ENABLED=0`. It writes `projects/doup_bindgen/bin/doup_bindgen-<os>-<arch>[.exe]` (already gitignored) & is
  registered in `build`.
- `test:unit` & `test:integration` pick the new modules up from `go.work`. The freshness tests fail with a hint to run
  the generate task, rather than the test tasks depending on generation.

## Risks / Trade-offs

- [`jsonrpc2` changes how it classifies or closes on messages] → The stream guard (D5) means `jsonrpc2` only ever sees
  well-formed single messages. Each guarded case has a runtime test, so an upgrade that breaks one fails loudly.
- [Ajv & `santhosh-tekuri` report a meta-schema failure at different instance locations] → Fixtures match "at or under"
  the expected pointer, as the Bun check does, & Go ignores `# keyword:`. A fixture that diverges gets a more general
  pointer, never a second copy.
- [Compiling the OpenRPC document as a JSON Schema resource has odd effects, eg: root keywords] → D3 removes the root
  `$schema` & only compiles Schema Object locations. Unknown keywords are ignored by 2020-12. The `document-root-schema`
  & `document-schema-reference` fixtures cover it.
- [Pointer-heavy Go structs are clumsy] → That is accepted for honest "no value" semantics. The runtime offers a generic
  `doupjsonrpc.Ptr(v)` helper.
- [The supported schema subset is too small for real interfaces] → A raw JSON fallback with a warning never blocks
  generation. ADR-0022 lets the subset grow, eg: tagged unions, when the proxy & plugin documents need it.
- [Out-of-repo plugins pair bindings with the wrong runtime version] → The version guard constant (D5) makes that a
  build error.
- [A plugin floods the host with calls & `AsyncHandler` spawns a goroutine for each] → Not solved here, see Open
  Questions. The host change owns its limits.
- [A host handler's plain error text reaches an untrusted plugin as a `-32603` message] → The runtime documents this.
  Host handlers return `*doupjsonrpc.Error` values or errors safe to share. The proxy & host changes review their
  handlers for it.

## Migration Plan

Nothing to migrate. To roll back:

- delete `projects/doup_jsonrpc` & `projects/doup_bindgen`;
- delete `projects/doup_openrpc`'s `go.mod`, `go.sum`, `lib.go`, `src/`, `gen/` & `scripts/generate.ts`;
- revert the README, the fixture `# expect:` lines & the new fixtures;
- remove the modules from `go.work` & the new tasks from `Taskfile.yaml`;
- delete ADR-0021 & ADR-0022, & revert the notes in ADR-0008 & ADR-0014 & the index.

## Open Questions

- Should the runtime cap how many incoming calls it handles at once, eg: answering `-32000` "busy" beyond a limit? That
  would add a requirement to `bindings/calls` without changing any existing one. It is best decided with the host's
  plugin supervision, which knows which side is untrusted.
