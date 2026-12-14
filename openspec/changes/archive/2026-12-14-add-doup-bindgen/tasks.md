# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to record **ADR-0021, "Generated bindings import a per-language runtime library"** (tags:
      plugins, interface, sdk), as `accepted`. It records design D5's decision:
  - generated code is thin, & a hand-written runtime per language, for Go `projects/doup_jsonrpc` wrapping
    `sourcegraph/jsonrpc2`, owns framing, the stream guard, dispatch, `_meta` & errors;
  - the runtime fixes conformance gaps in the wrapped library, eg: batches & malformed messages closing the connection;
  - each target supports a subset of the protocol values the standard defines & refuses documents needing others. `http`
    is supported by no target yet;
  - a version guard constant ties generated code to its runtime.

  Options: self-contained generated code; a runtime inside `doup_bindgen`; a runtime inside `doup_openrpc`. Verify the
  file exists & `pixi run -- dprint check docs/decisions/*.md` passes.
- [x] 1.2 Use the `adr` skill to record **ADR-0022, "Map JSON Schema to native types with our own mapper, falling back
      to raw JSON"** (tags: plugins, interface, sdk), as `accepted`. It records design D6 & D7:
  - our own target-neutral mapper over a documented subset;
  - the subset as listed in the `bindings/types` spec;
  - a raw JSON fallback with a warning, never a failure;
  - the subset may grow without a new ADR.

  Options: `omissis/go-jsonschema`; quicktype; failing on unsupported schemas. Verify `dprint check` passes.
- [x] 1.3 Add a note to the More Information of
      [ADR-0014](../../../docs/decisions/0014-describe-the-protocol-in-a-top-level-object.md): each generator target may
      support a subset of the protocol values & refuses documents needing others, & no target supports `http` yet,
      linking ADR-0021. Add links to ADR-0021 & ADR-0022 in
      [ADR-0008](../../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md)'s More Information.
      Add both new rows to `docs/decisions/README.md`. Verify `dprint check` passes & the index lists 0000–0022 in
      order.

## 2. The document loader (`interface-description/loading`)

- [x] 2.1 Make `projects/doup_openrpc` a Go module, per D1 & D4:
  - `go mod init github.com/brad-jones/doup-openspec/projects/doup_openrpc` & `go work use ./projects/doup_openrpc`;
  - write `projects/doup_openrpc/scripts/generate.ts`, an executable Crust script with `help()` & `schema()` & exported
    `generateMetaschema()`. It writes `gen/metaschema/spec.schema.json` (a byte copy) & `gen/metaschema/metaschema.go`
    (`// Code generated ... DO NOT EDIT.`, `package metaschema`, `//go:embed`);
  - add the `generate:doup_openrpc` task (`sources`: `spec.schema.json` & the script; `generates`: `gen/**`) & run it.

  Verify running the task twice leaves `git status` clean the second time, & `pixi run -- go build ./projects/
  doup_openrpc/...` with `CGO_ENABLED=0` succeeds.
- [x] 2.2 In `src/`, parse a document into a `yaml.Node` tree & convert it to JSON values (D2):
  - choose the format by `.json`/`.yaml`/`.yml`, rejecting other extensions & naming the file;
  - pre-check `.json` with `json.Valid`;
  - reject non-string keys & duplicate keys, each at its JSON pointer;
  - keep numbers as `json.Number`;
  - build the pointer → line & column index;
  - encode the JSON form, keeping key order.

  Unit tests cover each spec scenario of "Document file formats" & "Unique keys", the JSON form of a YAML document, &
  positions. Verify `pixi run -- gotestsum -- ./projects/doup_openrpc/...` passes.
- [x] 2.3 Validate against the embedded meta-schema with `santhosh-tekuri/jsonschema/v6` (D3 step 1):
  - draft 2020-12;
  - a loader that knows only the meta-schema's `$id` & the 2020-12 meta-schema, & fails every other URL;
  - each leaf error becomes a `Problem{Pointer, Line, Column, Message}`;
  - `*InvalidDocumentError` lists every problem, sorted by position.

  Add a test asserting the embedded copy equals `projects/doup_openrpc/spec.schema.json`, with a hint to run `task
  generate:doup_openrpc`. Add a table test over the fixtures:
  - every `examples/*` & `testdata/valid/*` loads;
  - every `testdata/invalid/*` fails with a problem at or under its `# expect:` pointer. `# keyword:` is ignored.

  Add `go get` & run `pixi run -- task tidy`. Verify the tests pass.
- [x] 2.4 Check the rules beyond the meta-schema (D3 steps 2 & 3):
  - unique method names per direction, unique param names & unique error codes, after resolving references;
  - optional params after required ones;
  - example param names match the method's params;
  - Reference Objects resolve as local JSON pointers, with cycles reported;
  - a non-local `$ref` is unsupported;
  - each resolved target is validated against the meta-schema `$defs` entry for its kind & the place-dependent rules,
    eg: no example `result` for a notification, & a referenced Content Descriptor not named `_meta`;
  - a Link Object's `method` resolves to a method.

  Checks run even after meta-schema problems & skip what they can't read. Prepend `# expect: <pointer>` to every
  `testdata/unchecked/*` fixture. Add `unchecked/` fixtures for a duplicate param, a duplicate error code through a
  reference, an optional param before a required one, & a link to an unknown method. Extend the table test so every
  `unchecked/*` fixture fails at its pointer. Add inline tests for an external-file reference & several problems
  reported at once. Verify the Go tests & `pixi run -- task test:doup_openrpc` (the Bun check, unchanged) both pass.
- [x] 2.5 Check `$ref`s in Schema Objects (D3 step 4):
  - add the document, with the root `$schema` removed, as a resource of a second compiler with the same no-network
    loader;
  - compile every Schema Object location;
  - map compile errors to problems at the `$ref`.

  Add an `unchecked/` fixture with a dangling schema `$ref` inside a property. Add inline tests that an `rpc.discover`
  result `$ref` to the meta-schema's `$id` loads offline, & that the `document-root-schema` &
  `document-schema-reference` fixtures still load. Verify the tests pass.
- [x] 2.6 Build the normalized, typed view & the public API (D3):
  - `Load`, `Parse`, `Format`, `Problem` & `InvalidDocumentError`;
  - `Document` with `Info`, `Protocol` (nil when absent), `Exports()`, `Imports()`, `Components` & `JSON()`;
  - `Method`, `ContentDescriptor`, `ErrorObject` & `Schema` with `Pointer()` & `Resolve()`;
  - `methods` read as `exports`, references replaced, & defaults applied (`paramStructure: either`, `required: false`).

  Re-export them all from `lib.go` (aliases & thin wrappers only). Unit tests cover the "Normalized view" scenarios.
  Verify the tests pass & `pixi run -- task lint` reports nothing for the module.
- [x] 2.7 Update `projects/doup_openrpc/README.md`:
  - the layout gains `go.mod`, `lib.go`, `src/`, `gen/` & `scripts/generate.ts`;
  - "Validating a document" explains how to use `Load` from Go, which checks every rule;
  - "What comes next" marks the library done & points to `doup_bindgen`;
  - Licensing says `gen/metaschema/spec.schema.json` is Apache-2.0 & the Go code MIT.

  Verify `dprint check` & `task test:doup_openrpc` (it validates documents embedded in the README) pass.

## 3. The Go runtime (`bindings/calls`)

- [x] 3.1 Create `projects/doup_jsonrpc` as a library module (`go mod init`, `go work use`, `src/`, `lib.go`). Add
      `github.com/sourcegraph/jsonrpc2` with `go get` & run `pixi run -- task tidy`. Verify `CGO_ENABLED=0 go build
      ./projects/doup_jsonrpc/...` succeeds.
- [x] 3.2 Write the `content-length` `ObjectStream` (D5):
  - it writes exactly `Content-Length: N\r\n\r\n`, ignores other header fields & reads exactly N bytes;
  - a missing or invalid length, or EOF inside a message, ends the stream with a protocol error;
  - the guard answers non-JSON content with `-32700`, a batch with `-32600`, & JSON that is neither a well-formed
    request/notification nor a response with `-32600`. Each answer has a `null` id, is written under the shared write
    mutex, & is followed by the next read.

  Unit tests over `net.Pipe` cover:
  - every `interface-description/protocol` content-length scenario, including non-ASCII & newlines;
  - "Batches are rejected", "Malformed messages" & "Broken framing".

  Verify `gotestsum -- -race ./projects/doup_jsonrpc/...` passes.
- [x] 3.3 Write `Conn` around `jsonrpc2.Conn` with `AsyncHandler` & the dispatcher, from a method table of name, kind,
      param structure, ordered & required param names, & a decode-and-call closure. It:
  - answers unknown methods with `-32601` & ignores unknown notifications;
  - answers a request for a notification method with `-32600` & ignores a notification for a request method;
  - turns positional params into named ones, & rejects a structure the method doesn't accept with `-32602`;
  - checks required params (`-32602`), with decode failures also `-32602`;
  - sends `*Error` responses as they are, & plain errors as `-32603` with their text;
  - sends notification handler errors to `WithErrorHandler` (stderr by default).

  `Error.Is` matches by code, & `WithData` copies the error with data. Unit tests cover every scenario of "Typed calls",
  "Notifications", "Declared errors", "Other handler errors", "Unknown methods", "Invalid params", "Calls must match
  their method's kind" & "Param structures". Verify the tests pass with `-race`.
- [x] 3.4 Write `Meta`, `MetaFrom(ctx)` & `WithMeta(ctx, m)`:
  - incoming `_meta` is split out of by-name params before decoding, & put in the handler's context;
  - outgoing by-name params get `_meta` merged in, defaulting to the `traceparent` & `tracestate` of the call being
    handled;
  - positional calls never carry `_meta`;
  - no params & no `_meta` sends no `params` member.

  Unit tests cover "Receiving _meta" & "Sending _meta". Verify the tests pass.
- [x] 3.5 Finish the runtime:
  - `Call` & `Notify` with context cancellation;
  - `Done()`, `Err()` & `Close()`. Handler contexts are cancelled when the connection ends, & pending calls fail with
    `ErrClosed`, wrapping the reason;
  - `Stdio()`;
  - answering `rpc.discover` from the table's document JSON;
  - the `GeneratedCodeVersion1` guard constant & `Ptr[T]`.

  Unit tests cover "Concurrent calls" (a handler calling back, two calls finishing out of order), "Cancelling a call",
  "The end of a connection" & "Service discovery is answered for the component". Verify the tests pass with `-race` &
  `pixi run -- task lint` is clean for the module.
- [x] 3.6 Write `projects/doup_jsonrpc/README.md`:
  - what the runtime is & that it is used through generated bindings;
  - the connection lifecycle, `_meta`, errors, `Stdio()` & the stdout rule;
  - the stream guard & why it exists;
  - that plain handler error text reaches the other side;
  - the version guard.

  Verify `dprint check` passes.

## 4. The generator (`bindings/generator`, `bindings/types`)

- [x] 4.1 Create `projects/doup_bindgen` as a library with an executable (`go mod init`, `go work use`, `src/`,
      `lib.go`, `cmd/`), requiring `doup_openrpc` through `replace ../doup_openrpc`. Run `pixi run -- task tidy`. Verify
      `CGO_ENABLED=0 go build ./projects/doup_bindgen/...` succeeds.
- [x] 4.2 Write identifier handling:
  - split names into words on non-alphanumerics & lower-to-upper case changes;
  - join them as Go exported identifiers, with the initialisms list (`ID`, `URL`, `JSON`, `HTTP`, `API`, ...);
  - default a package name from the output directory, & validate given names.

  Table tests cover the "Identifiers" & "Go package name" scenarios (`host.log` → `HostLog`, `Dependency.v1_2-beta` →
  `DependencyV12Beta`, `repoUrl` → `RepoURL`, `gen/ecosystem_plugin` → `ecosystemplugin`). Verify the tests pass.
- [x] 4.3 Build the target-neutral model (D6) from a loaded document:
  - refuse a document without `protocol`, & ask the target whether it supports the declared values;
  - methods per direction, with kind, param structure, params, result & errors;
  - the type graph per `bindings/types` & D7, with inline types named by place, `Import`/`Export` prefixes, cycles found
    & warnings carrying JSON pointers for each raw JSON fallback.

  Unit tests cover every `bindings/types` requirement at the model level, & "The document must declare a protocol" &
  "Protocols a target supports". Verify the tests pass.
- [x] 4.4 Write the Go emitter (D7, D8):
  - templates embedded in `src/`;
  - the five fixed `bindings_*.go` files, rendered & `go/format`ted, each with the `// Code generated by doup_bindgen
    from <document relative to --out>. DO NOT EDIT.` header;
  - struct tags & `omitempty` per D7, doc comments from summaries & descriptions, & `Deprecated:` paragraphs;
  - the method tables, `Exports`/`Imports`, `NewComponent`/`NewPeer`, `ExportsClient` & `Discover`, & declared error
    vars;
  - the `doupjsonrpc.GeneratedCodeVersion1` reference;
  - collisions, including with reserved names, fail generation naming both sources.

  Unit tests check headers, collisions & that generating twice is byte-identical. Verify the tests pass.
- [x] 4.5 Write `Generate(Options{Document, Target, Out, Package}) (Result{Warnings}, error)` & `cmd/main.go` (`flag`;
      `--target`, `--out`, `--package`, one positional document):
  - write warnings to stderr;
  - exit 0 when the bindings were written, 1 when the document or generation failed, & 2 on a usage error;
  - unknown targets list `go`;
  - write nothing unless generation succeeds, create `--out` if needed, & touch only the fixed file names.

  Re-export `Generate`, `Options` & `Result` from `lib.go`. Unit tests cover "Targets", "Only valid documents" & "The
  generator owns only its files". Verify the tests pass.
- [x] 4.6 Add `build:doup_bindgen`, which depends on `generate:doup_openrpc` & uses `for:` over the six `GOOS`/`GOARCH`
      pairs with `CGO_ENABLED=0`. It writes `projects/doup_bindgen/bin/doup_bindgen-<os>-<arch>[.exe]`. Register it in
      `build`, replacing the placeholder echo. Verify `pixi run -- task build` produces all six binaries & the linux one
      runs `--help`.
- [x] 4.7 Write `projects/doup_bindgen/README.md`:
  - usage, flags & exit codes;
  - the `go` target's protocol support;
  - the Go API it emits, with the plugin & host snippets from D8;
  - the type mapping table & the fallback warning;
  - the library API;
  - how `generate:doup_bindgen` regenerates the test fixtures.

  Verify `dprint check` passes.

## 5. End-to-end tests (`projects/doup_bindgen/tests`)

- [x] 5.1 Create the tests module (`go mod init .../projects/doup_bindgen/tests`, `go work use`), with `replace`s for
      `doup_bindgen`, `doup_openrpc` & `doup_jsonrpc`. Add the fixture documents `tests/testdata/types.openrpc.yaml`
      (every row of D7, a recursive `Node`, nullable & optional members, an `if`/`then` fallback) &
      `tests/testdata/calls.openrpc.yaml` (by-position, either, `ping` both ways, declared & inline errors,
      notifications, `rpc.discover`). Add `generate:doup_bindgen`, which uses `for:` over those two & the standard's
      `examples/plugin.openrpc.yaml` into `tests/gen/{types,calls,plugin}`, & run it. Run `pixi run -- task tidy`.
      Verify running the task again leaves `git status` clean & the tests module builds with `CGO_ENABLED=0`.
- [x] 5.2 Add a freshness test that calls `doupbindgen.Generate` for each fixture into a temp dir & compares every file
      byte for byte with `tests/gen/<name>/`, failing with a hint to run `task generate:doup_bindgen`. Verify it passes,
      & fails after hand-editing a generated file (then revert).
- [x] 5.3 Add component ↔ peer tests over `net.Pipe` with the `plugin` & `calls` packages. They cover each
      `bindings/calls` scenario through generated code, including:
  - the plugin & host from one document;
  - a declared error recognised with `errors.Is`;
  - `host.log` carrying the call's `traceparent`;
  - calling back while handling;
  - positional & either calls;
  - `Discover`.

  Verify `pixi run -- task test:integration` passes.
- [x] 5.4 Add round-trip tests with the `types` & `plugin` packages for every `bindings/types` scenario, including:
  - `discoverDeps`' example result;
  - the optional nullable `registry` being left out;
  - a nested `Node` tree;
  - an optional member decoding as "no value".

  Verify the tests pass.
- [x] 5.5 Add `tests/cmd/fixtureplugin/main.go`, a component using the `plugin` package over `doupjsonrpc.Stdio()` that
      writes noise to stderr. Add a test that builds it into a temp dir & starts it with `exec.Cmd`. The test drives it
      through the peer side & tees its stdout into a frame parser, asserting stdout held only frames. It also kills the
      process mid-call & asserts the call fails with `ErrClosed`. Verify the tests pass.
- [x] 5.6 Add CLI tests that build `../cmd` into a temp dir & run it:
  - status 2 & usage without a document;
  - status 1 & `go` listed for `--target rust`;
  - status 1 & nothing written for a dangling-reference document, a document without `protocol` & an `http` document;
  - status 0 with a warning naming the JSON pointer for the types fixture;
  - a hand-written `plugin.go` in `--out` left unchanged.

  Verify the tests pass.
- [x] 5.7 Add `tests/missinghandler/main.go` with `//go:build missinghandler`, implementing `plugin.Exports` without
      `DiscoverDeps`. Add a test that runs `go build -tags missinghandler ./missinghandler` & asserts it fails naming
      the missing method. Verify the test passes & `task lint` doesn't build the tagged file.

## 6. Integration checks

- [x] 6.1 Walk every requirement & scenario in the four new specs, & the `interface-description/*` scenarios the
      meta-schema can't check. Verify each is covered by a named test, & fix any gap in the group that owns it.
- [x] 6.2 Verify these all pass:
  - `pixi run -- task lint`, `pixi run -- task test` & `pixi run -- task build`;
  - `CGO_ENABLED=0 go build ./...` in each new module;
  - every generate task leaving `git status` clean;
  - `pixi run -- openspec validate add-doup-bindgen --strict`.

## Workflow follow-up

- Archive the change, syncing its specs into `openspec/specs/interface-description/loading/` &
  `openspec/specs/bindings/`. Check that ADR-0021, ADR-0022 & the ADR-0008/0014 notes are in the index.
- Next changes:
  - the TypeScript target, wrapping `vscode-jsonrpc`;
  - the Python target, wrapping pygls' JSON-RPC layer;
  - the proxy & plugin interface documents, generated with this tool;
  - deciding the concurrent-handler cap (design Open Questions) with the host's plugin supervision.
