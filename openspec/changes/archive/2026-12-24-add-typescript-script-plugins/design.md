# Design

## Context

See proposal.md for why, & the delta specs for the behavior. What exists today:

- `doup_config` parses a script `use` into a `ScriptRef` (absolute, symlink-resolved path & a `typescript` or `python`
  language) & checks it is a regular file inside the repository. `PluginRef.Name()` is the file name without its
  extension. Scripts are never locked.
- `doup_host.Resolve` (`projects/doup_host/src/resolve.go`) returns an `*UnsupportedPluginError` for every script. A
  `PluginSpec` is an image pinned by digest, a name, `with` & network rules. `plugin.start` (`container.go`) runs
  `spec.Image` with its default entrypoint, the config & proxy env vars & the proxy CA written as a file
  (`doupsandbox.Spec.Files`), & a workspace mount for ecosystems. Notes plugins are found from the ecosystem image's
  labels (`notes.go`).
- `doup_core` uses `PluginSpec.Digest` as a plugin's identity in pull request fingerprints (`repo.go`).
- `doup_bindgen` builds a target-neutral `Model` (`src/model.go`,
  [ADR-0022](../../../docs/decisions/0022-map-json-schema-to-native-types-with-our-own-mapper.md)) that only the `go`
  target emits, over the Go runtime `doup_jsonrpc`
  ([ADR-0021](../../../docs/decisions/0021-generated-bindings-import-a-per-language-runtime-library.md)).
  [ADR-0008](../../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md) names `vscode-jsonrpc` as
  the TypeScript target's library, &
  [ADR-0010](../../../docs/decisions/0010-script-plugins-declare-dependencies-inline.md) says scripts run in a runtime
  image with inline dependencies.
- The repo is a Bun workspace (`package.json`, `projects/doup_action`), with TypeScript tests run by `bun test` from
  `task test:unit`. dprint formats TypeScript.
- A throwaway check (not kept) confirmed the runtime approach in `docker.io/oven/bun:1-slim` (Bun 1.5): a script in
  `/doup/plugin/` imported a package from `/doup/node_modules/` & the versioned imports `yaml@2` & `semver@^7`, as a
  non-root uid, with `bun run --install=fallback`. Without `--install=fallback`, the `node_modules` dir turns
  auto-install off & `yaml@2` fails to resolve.

This change records
[ADR-0067](../../../docs/decisions/0067-generate-typescript-bindings-checked-at-run-time-over-a-vscode-jsonrpc-runtime.md)
& [ADR-0068](../../../docs/decisions/0068-run-typescript-script-plugins-with-bun-and-the-sdk-the-host-supplies.md).

## Goals / Non-Goals

**Goals:**

- A script plugin is one file that imports `@doup/plugin`, implements a role's methods & declares its other packages
  inline, with no build step, `package.json` or published package.
- A script plugin gets every guarantee an image plugin gets: sandbox, proxy session, secrets as placeholders, network
  rules, crash & error handling. The host's code paths after start stay shared.
- The TypeScript bindings meet `bindings/calls` & `bindings/types` as the Go bindings do, & interoperate with them.

**Non-Goals:**

- Python script plugins, a `python` target, & a `uv` runtime (the follow-up).
- Publishing `@doup/plugin` or `@doup/jsonrpc` to npm, or type definitions for editors.
- Script plugins of the notes role. Notes plugins are declared by an ecosystem image's labels, so a script can't be one,
  though the SDK can serve the role.
- Caching a script's installed packages between containers. The proxy's response cache already serves repeats.
- The `http` transport in the TypeScript target, as in the Go one.

## Decisions

### D1. TypeScript first, Python next, in separate changes

The issue's owner asked for TypeScript first. Python needs its own target, runtime, SDK & image, & is a clean follow-up
on top of the pattern set here. A Python script fails with an "unsupported plugin" error saying Python script plugins
are not supported yet (in the host & in `doup add`), rather than the generic message. Rejected: both in one change,
which doubles the review surface without sharing more code than the host's script path.

### D2. The bindings: one module, wire names, checked at run time ([ADR-0067](../../../docs/decisions/0067-generate-typescript-bindings-checked-at-run-time-over-a-vscode-jsonrpc-runtime.md))

The `typescript` target writes one file, `bindings.ts`. It holds a header, the types, a `TypeDesc` (a plain data
description of each named type), the handler interfaces `Exports` & `Imports`, a method table per side, the document's
JSON, & `newComponent(stream, makeExports)` & `newPeer(stream, makeImports)`, mirroring Go's `NewComponent` & `NewPeer`.
Each side's client class calls the other side's methods with typed params & results. When the document exports
`rpc.discover`, the component answers it with the document's JSON without a handler, & the peer's client offers
`discover()`; it is never part of `Exports` nor of the missing-handler check, as in Go. The module imports only
`@doup/jsonrpc`, as the namespace `rpc` (`import * as rpc from "@doup/jsonrpc"`), so none of the runtime's names can
collide with a document's, & references its version guard `rpc.GeneratedCodeVersion1` (ADR-0021).

- Summaries & descriptions become JSDoc comments on types, members & methods, & `deprecated: true` becomes a
  `@deprecated` tag, as `bindings/types`'s "Descriptions become documentation" asks of every target. A unit test covers
  both.

- Record members keep their wire names, so encoding is `JSON.stringify` of the checked value, with no renaming. Types &
  interfaces use the `go` target's names (`goName`), methods its lower camel form, as `bindings/generator` says.
- Types are erased at run time, so the runtime checks values against the descriptors as they are decoded (params &
  results received) & encoded (params & results sent). A mismatched received request is `-32602`, a mismatched received
  result fails the call, & a mismatched outgoing value fails before it is sent (`-32603` for a handler's result). The
  checker is one interpreter in the runtime, unit tested once. It strips `null` from optional members, & writes a
  record's implied tag (`Named.ImpliedTag`) when it encodes one.
- Tagged unions are TypeScript discriminated unions: `({ tag: "v" } & VariantRecord) | ...`. A variant's own record has
  no tag member, matching `bindings/types`, yet every union value holds its tag, as TypeScript code expects.
- Output is written in one fixed layout, & its second & third lines are `// dprint-ignore-file` & `//
  deno-fmt-ignore-file`, the directives dprint (by default & in the deno style this repo uses) & deno fmt honour, so the
  repository's formatter leaves it unchanged whatever a document holds: a layout dprint would never rewrite can't be
  promised for every document, as long type expressions get wrapped. `task lint`'s `dprint check` covers the committed
  fixtures.
- `--package` with the `typescript` target is a usage error, as nothing in TypeScript uses it.
- The names the module declares itself (`Exports`, `Imports`, `ExportsClient`, `ImportsClient`, `newComponent`,
  `newPeer`, the descriptors' & tables' names) & the globals it relies on (`Record`, `Error`, `Promise`, `Array`,
  `Object` & `JSON`), & `rpc`, are reserved in the module's scope, as Go's `reservedGoNames` are, so a document naming a
  type after one fails with an identifier collision naming both. A unit test covers it.
- The module is type checked in strict mode: each TypeScript project's `tsconfig.json` (with `strict` &
  `noUncheckedIndexedAccess`) covers its own sources & generated files, & `task lint` runs `tsc --noEmit -p` on each of
  `projects/doup_jsonrpc_ts`, `projects/doup_plugin_ts` & `projects/doup_bindgen/tests/gen-ts`.

- Decoding a record drops members its type doesn't declare, as Go's `encoding/json` does, so the two targets round trip
  the same values.
- `newComponent` & `newPeer` check, at run time, that the handlers object has a function for every method of the side it
  handles, throwing an error naming the first missing one before anything is read, as `bindings/calls` asks of untyped
  callers too. `serve*` fills the optional methods first (D4).
- The version guard is a type & a run-time check: the module declares `const generatedCodeVersion: 1 =
  rpc.GeneratedCodeVersion1`, which fails `tsc` against a runtime without it, & calls `rpc.requireVersion(1)` at load,
  which throws against a runtime that doesn't support it, as a namespace import of a missing export is only `undefined`
  at run time.

Rejected: one file per concern as Go does (TypeScript has no package to join them, so imports between them would add
noise); validating with the document's JSON Schema at run time (needs a validator library in every script, & its errors
don't match the model's subset); emitting a check function per type (more generated code for the same behavior).

### D3. The runtime `@doup/jsonrpc` wraps vscode-jsonrpc through its star handlers (ADR-0067)

`projects/doup_jsonrpc_ts` (package `@doup/jsonrpc`) is the TypeScript counterpart of `doup_jsonrpc`. Per ADR-0008 it
wraps `vscode-jsonrpc` (`createMessageConnection`), which matches responses to requests & writes Content-Length frames.
It closes the library's gaps against `bindings/calls`:

- **Reader**: its own `MessageReader` parses Content-Length frames. It answers non-JSON with `-32700`, a batch with one
  `-32600` & a `null` id, & JSON that isn't a request, notification or response with `-32600`, & keeps the connection.
  Only valid messages reach vscode-jsonrpc.
- **Writer**: its own `MessageWriter` writes each frame, header & body, in one `write`, behind one queue. The guard's
  answers go through that same writer, so they can never land between the header & body of a frame vscode-jsonrpc is
  writing, as they could with its stock writer, which writes the two apart. A unit test sends invalid messages while
  responses are being written.
- **Dispatch**: one star request handler & one star notification handler route by the generated method table. They
  answer an unknown method `-32601`, a request for a notification method `-32600`, & ignore a notification for a request
  method, as the spec says. They take `_meta` out of by-name params before checking them, & run the handler inside an
  `AsyncLocalStorage` context holding the call's `_meta` & an `AbortSignal`. A handler's error that isn't an `RpcError`
  becomes `-32603` with the error's own message, not vscode-jsonrpc's "Request X failed with message: ..." prefix.
- **Calls**: by-name params as an object (with `_meta` carrying the handled call's `traceparent` & `tracestate`, or the
  caller's own), by-position as an array without `_meta`. An `AbortSignal` stops waiting with its reason: the runtime
  races the signal against vscode-jsonrpc's promise itself, passes it no `CancellationToken` (which would send
  `$/cancelRequest`, a notification the Go side ignores), & ignores the late resolution when a response does arrive.
- **Null results**: a request whose result only allows `null` (eg: `applyUpdates`) has a handler returning
  `Promise<void>`, answered with `null`, & a client call resolving to `void` on any successful response, whatever its
  result, as `bindings/calls`'s "Requests whose result is always null" asks; checking such an answer is the host's job,
  as `host/plugins` does for every plugin answer.
- **End**: when the stream ends every waiting call fails saying the connection closed, every handler's signal fires, &
  `conn.closed` resolves with why.

Rejected: our own JSON-RPC implementation (contradicts ADR-0008 for little gain, as the gaps are closed at the edges);
vscode-jsonrpc's typed `onRequest` registrations (they spread by-position params & cannot tell `-32600` cases apart).

### D4. The SDK `@doup/plugin` is a Bun workspace project

`projects/doup_plugin_ts` (package `@doup/plugin`) holds the generated bindings of `doup_plugin`'s three documents in
`gen/{ecosystem,platform,notes}/bindings.ts`, generated by its own `Taskfile.yaml` (`plugin_ts:generate`), & the SDK in
`src/`, exported from `index.ts`:

- `serveEcosystem(exports)`, `servePlatform(exports)` & `serveNotes(exports)` check every exported method is implemented
  (naming the first missing one & exiting non-zero), serve on `process.stdin` & `process.stdout`, & exit `0` once stdin
  ends. Each handler gets `(params, ctx)`, `ctx.host` being the role's imports & `ctx.signal` the call's.
- When the SDK module is first evaluated, it keeps `process.stdout.write` for the protocol & replaces it, &
  `console.debug`, `log`, `info`, `warn` & `error`, with functions writing to standard error, so a script's top-level
  output can't corrupt the stream. Once serving starts the console functions format their arguments (`util.format`) &
  send `host.log` at the matching level, carrying the current call's trace context. This is both the "standard logger"
  of `plugin-interface/shared` & what keeps stdout clean. `logger.<level>(message, attrs)` adds structured attributes. A
  failure to send falls back to standard error (ADR-0012).
- `PluginError` with `kind`, `message` & `causes`, & one constructor per kind (eg: `notFound(message, ...causes)`), turn
  into the declared error's code & `data.causes`, the codes from
  [ADR-0024](../../../docs/decisions/0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md).
- Each role's types & errors are re-exported as a namespace, `ecosystem`, `platform` & `notes` (eg:
  `ecosystem.Dependency`, `ecosystem.ErrRunExited`), so names the roles share never collide, where `doup_plugin`'s
  `lib.go` prefixes them, as Go has no namespaces.

The two TypeScript projects join the root `package.json`'s `workspaces`, depend on `vscode-jsonrpc` & `@types/bun` only
(& `@doup/plugin` on the workspace package `@doup/jsonrpc`), & `task test:unit`'s `bun test` line gains
`./projects/doup_jsonrpc_ts/`, `./projects/doup_plugin_ts/` & `./projects/doup_bindgen/tests/gen-ts/`.

Script authors may leave out the methods a role's document calls optional, `resolveSources` (ecosystem) &
`inspectBranches` (platform): `serve*` fills them with a handler failing with the `Unsupported` kind, which the host
already reads as "not implemented". The documents only say so in prose, so the SDK lists these two by name, & a test
checks each is still in its document. Every other method must be implemented, as Go plugins must.

### D5. The host supplies the SDK as a bundle ([ADR-0068](../../../docs/decisions/0068-run-typescript-script-plugins-with-bun-and-the-sdk-the-host-supplies.md))

`doup_host` gets a `Taskfile.yaml` whose `generate` task bundles `@doup/plugin` (with `@doup/jsonrpc` & `vscode-jsonrpc`
inlined) with `bun build --target=bun --format=esm` into `gen/sdk/typescript/index.js`, committed. The same task (a
script, `projects/doup_host/scripts/bundle-sdk.ts`, a Crust CLI over an exported `bundleSdk(outDir)`, taking the output
dir as its argument so the freshness test can rebuild into a temp dir) also writes `gen/sdk/typescript/package.json`
(`{"name": "@doup/plugin", "type": "module", "main": "index.js"}`, with the version `0.0.0`, as the host's version is
what matters) & `gen/sdk/typescript/sdk.go`, a generated Go file (with the `// Code generated ... DO NOT EDIT.` header)
in package `typescript` that `go:embed`s both, as `doup_openrpc/gen/metaschema` does, since `go:embed` in `src/` can't
reach `gen/`'s files. `doup_cli`'s build depends on `:host:generate`. The task's `deps` are `:init:bun` (for
`vscode-jsonrpc`) & `:plugin_ts:generate` (whose own dep is `:openrpc:generate`), & its `sources` both TypeScript
projects, `bun.lock` & the script. The `doup_host` & `doup_cli` Taskfiles include `init`, `openrpc` & `plugin_ts` (&
`host`, for `doup_cli`) as internal, `:`-aliased includes, as AGENTS.md asks. As the bundle is machine written,
`dprint.json` excludes `projects/doup_host/gen/**` & `.gitattributes` marks it `linguist-generated`, so `task fmt` never
rewrites it & `task lint`'s `dprint check` passes. Every script container gets
`/doup/node_modules/@doup/plugin/package.json` & `index.js` written into it, so the SDK always matches the host & needs
neither the network nor a registry. A host test checks the embedded bundle exports the three `serve*` functions, & an
end to end test (it needs `bun`, & runs on Linux only, as `bun build` may write paths or line endings differently
elsewhere) rebuilds the bundle into a temp dir & fails when it differs from the committed one, as the Go bindings'
freshness tests do.

Rejected: publishing to npm (a release step & credentials, & a script could pin an SDK that doesn't match its host); an
official runtime image with the SDK baked in (the owner wants bot admins to pick the image); importing the SDK by an
absolute path (reads badly, & a later npm package for editors would need a different import).

### D6. How a script container runs (ADR-0068)

`Resolve` turns a TypeScript script into a `PluginSpec` with a new `Script *ScriptSpec` (`File`: the base name,
`Source`: its bytes read at resolve time, `Language`) & `Digest` `sha256:<hex of Source>`, & no `Image`. A Python script
is an `*UnsupportedPluginError` saying Python script plugins are not supported yet. `ResolveUnlocked` passes scripts
through unchanged. `Resolve` refuses a script whose `Script.Path` isn't absolute (a plugin from a config that wasn't
loaded, whose path would otherwise resolve against the working dir), & a script it can't read, each with an error naming
the plugin & the path.

`plugin.start` then builds the sandbox spec from the script instead of an image:

- `Image`: the bot config's `TypeScriptImage()` (D7), which returns `script_runtimes.typescript` or `doup_config`'s
  `DefaultTypeScriptRuntime` (`docker.io/oven/bun:1-slim`). The host has no default of its own. The sandbox pulls it
  when missing, as for tools, & a failed pull fails the start as an image plugin's does, the error naming the plugin &
  the image.
- `Entrypoint: [bun]`, `Command: [run, --install=fallback, /doup/plugin/<File>]`, `WorkingDir: /doup/plugin`, so a
  repo's own `bunfig.toml` or `node_modules` in `/workspace` never applies.
- `Files`: the script at `/doup/plugin/<File>` (`0644`), the SDK files (D5), & the proxy CA as today.
- `Env`: the config & proxy env vars as today (Bun honours `HTTPS_PROXY` & `NODE_EXTRA_CA_CERTS`), then
  `BUN_INSTALL_CACHE_DIR=/tmp/doup-bun-cache` & `DO_NOT_TRACK=1`, as an ecosystem container runs as the workspace's
  owner, whose home may not be writable. A platform or notes script container has no workspace & so runs as the runtime
  image's default user, as an image plugin's does.

`LoadEcosystem` & `LoadPlatform` fill a script spec's `Image` with that runtime image as it is loaded, so the spans,
logs & `PluginSpec.LogValue` that record `spec.Image` show the image the script runs in, & the script's file name is
logged beside it. Everything after start (connection, imports, crash, close) is the image path's. `Ecosystem.Notes` of a
script returns `*UnknownNotesPluginError` without reading labels. Writing the script as a file, not mounting it, means
what runs is what was hashed, & needs no Docker Desktop file sharing.

Rejected: mounting the script's file (an edit between hashing & running would change the plugin under the fingerprint);
the plugin's tool cache dir as Bun's install cache (sharing it between a plugin's containers is an optimisation the
proxy cache mostly gives already).

### D7. `script_runtimes` in the bot config

`DoupBotConfigFile` gets `ScriptRuntimes ScriptRuntimes` (`json:"script_runtimes,omitzero"`) with `TypeScript string`
(`json:"typescript,omitzero"`) & an `IsZero`, & `TypeScriptImage()` returning the default when empty. The schema allows
only `typescript`, a string. Load parses it as a plugin `use` is (`ParsePluginRef`) & requires an image with a `/` in
its name, eg: `oven/bun`, & no range: a bare name would read as an official doup plugin's short name, so it is refused
rather than guessed at. Failures name `script_runtimes.typescript`. Keying by language leaves room for `python`. The
image must have `bun` on its `PATH`, a Bun that supports `--install=fallback` & versioned imports (1.1 or later; the
default is 1.x), as the host runs it as the entrypoint; an image without it crashes the container as it starts, & the
crash's standard error says why. Rejected: locking the runtime image in `doup.lock` (a repo concern, while the owner put
the choice with the bot admin); one key per runtime (`bun`, `uv`), which leaks the runtime into config.

### D8. `doup add` accepts TypeScript scripts

A script argument is read from the config's dir, exactly as a `use` is & as `doup remove` reads one, not from the
current dir or `--dir`: then `add` & `remove` agree on what `./x.ts` means, & the path needs no rewriting. Rejected:
reading it from the start dir, which matches the shell's view but would make `doup remove ./apm.ts` miss what `doup add
./apm.ts` added from a subdirectory.

`doup_config` exports `ResolveScript(configDir, use string) (string, error)` from `lib.go`, built on its private
`scriptResolver`: the absolute, symlink-resolved path, or the same errors loading gives (missing, not a regular file,
outside the repository). It checks no extension, as `scriptResolver` doesn't: `addable` has already parsed the argument
with `ParsePluginRef`, which does. In `doup_core/src/add.go`, `addable` parses a requested `./` or `../` path as a
script & rejects Python, & `Add`, which has the config, calls `ResolveScript` & adds an ecosystem whose `use` is the
path as typed, cleaned (`path.Clean`, `./` kept) so its name is the typed file's, without locking. `Add` &
`pinUnversioned` dereference `ref.Image` today, so a script takes its own path through both. It is present when an
ecosystem's hydrated `Script.Path` is the same file. When another ecosystem, or another plugin asked for in the same
request, already has its name, it is rejected; so is an image named like an existing script ecosystem. Each error says
to add it by hand with an `id`, as a plugin named like the platform is: reporting `./tools/go.ts` as present because
`go@^0.1` exists would add nothing while seeming to succeed. A Python script is rejected as not supported yet. The CLI's
help drops "Script plugins aren't supported yet" & gains an example.

### D9. Tests across the languages

- `doup_jsonrpc_ts`: `bun test` units for every `bindings/calls` behavior over an in-memory duplex.
- `doup_bindgen`: Go unit tests for the TypeScript emitter (names, layout, every model row), a freshness test for
  committed TypeScript fixtures (`tests/gen-ts/`), & `bun test` files beside them driving the generated `types` &
  `calls` fixtures over the runtime. An e2e test runs a Go peer against a TypeScript component (`bun run`) to prove the
  two runtimes interoperate.
- `doup_plugin_ts`: `bun test` of the SDK over an in-memory duplex with the generated peer.
- `doup_host`: units for `Resolve` & the script container spec, & e2e tests (docker) running a script ecosystem (only
  `@doup/plugin`, no network), one with `yaml@2` through the proxy, a crash on a refused install, & a platform script.

## Risks / Trade-offs

- [The default image is a tag, so it moves] → A bot admin pins it with a digest, as the owner asked. The tag `1-slim`
  stays on Bun's major version.
- [`--install=fallback` & versioned imports are Bun behaviors that could change] → The host's e2e tests exercise both, &
  a bot admin can pin a Bun that works.
- [Bun's own install output, written natively during module resolution before any JavaScript runs, could reach stdout,
  where the SDK's guard can't stop it] → The throwaway check & Bun's docs show it on stderr. Checked again while
  verifying: Bun 1.5's auto-install writes nothing at all, so there is no install output to find in standard error, &
  the scenario only says the stream holds frames. The `yaml@2` end to end test asserts the protocol stream holds only
  frames, so a Bun that changes this fails it, & a bot admin can pin a Bun that doesn't. The fallback, should it be
  needed, is the host dropping non-frame bytes before the first frame.
- [Each container installs a script's packages again] → Through the proxy's response cache, so only the first install
  reaches the registry. Persisting Bun's cache is a later optimisation.
- [A plugin with `network: false`, or an `allow` list without the package registry, can't install packages] → By design:
  such a script can only use the SDK (& `network: false` can't be combined with secrets, as for any plugin). The crash's
  standard error says why, & the authoring guide says so.
- [Authors get no editor types for `@doup/plugin`] → The guide shows the SDK's surface. Publishing types is a follow-up.
- [Run-time checks cost CPU on every message] → Plugin messages are small & few. The checks are what make the types
  trustworthy at all.
- [vscode-jsonrpc reports some edge cases only to its logger, eg: a response without an id, & its default logger
  discards them] → The runtime gives it a logger writing to `process.stderr` directly (never through `console`, which
  would loop into `host.log`), so they reach the host's logs. The runtime's tests pin the behaviors the spec names.
- [The bundle in `doup_host/gen` can go stale against `doup_plugin_ts`] → `cli:build` depends on `host:generate`, whose
  `sources` include both TypeScript projects, & `bun.lock`, the bundle is deterministic for a given Bun, & the end to
  end freshness test fails on a stale one.
- [Bun honouring `HTTPS_PROXY` & `NODE_EXTRA_CA_CERTS` for its installs wasn't part of the throwaway check, which ran
  without the proxy] → The `yaml@2` end to end test runs through the real proxy & its CA, & would fail if Bun ignored
  either.
- [A script's digest is its content only, so re-pinning `script_runtimes.typescript`, or an inline range resolving to a
  newer package, doesn't change pull request fingerprints] → Accepted: it identifies the script, as the spec says. A new
  runtime image is the bot admin's change, not the repo's, & rebuilding every script plugin's pull requests on it would
  churn. The SDK moves with the host's version, as image plugins' host does.
- [ADR-0010 says the host mounts the script, & ADR-0068 writes it instead] → ADR-0068 refines that detail & ADR-0010
  points at it. ADR-0010 is not superseded: its decision, single-file scripts with inline dependencies in a runtime
  container, stands unchanged.

## Migration Plan

Additive. Rolling back reverts the change: script plugins are refused again.

## Open Questions

- The npm scope for a later published `@doup/plugin`, if `@doup` can't be had. The import name is all a script depends
  on, & the host provides it, so this can wait.
