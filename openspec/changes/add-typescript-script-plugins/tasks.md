# Tasks

## 1. TypeScript runtime (`@doup/jsonrpc`)

- [x] 1.1 Create `projects/doup_jsonrpc_ts` as a Bun workspace package `@doup/jsonrpc` (`package.json`, `tsconfig.json`,
      `README.md`, `index.ts`) depending on `vscode-jsonrpc`, add it to the root `package.json`'s workspaces & its
      `package.json` to `init:bun`'s `sources` (`taskfiles/init.yaml`); verify with `bun install` & `bun test
      projects/doup_jsonrpc_ts` finding the package.
- [x] 1.2 Implement the type descriptors & their checker (`src/types.ts`: scalars, integer, list, map, record with
      required, optional & implied tag, enum, union, any, raw, null, nullable, named refs) with `decode` & `encode` that
      name the path of a mismatch, per D2; verify with unit tests for every row & `bindings/types`'s TypeScript
      scenarios.
- [x] 1.3 Implement the Content-Length reader with the stream guard (`-32700`, batch & invalid message `-32600`, the
      connection kept) & the single-write, queued writer the guard shares, per D3; verify with unit tests over an
      in-memory duplex, including invalid messages sent while responses are being written.
- [x] 1.4 Implement `Conn`: star dispatch from a method table (unknown `-32601`, notification kinds, `-32602` on bad
      params, `-32603` with the error's message, declared `RpcError`s), `_meta` in & out through `AsyncLocalStorage`,
      by-name & by-position params, `AbortSignal` cancellation without a token, null-result requests, `rpc.discover`,
      `closed` & handler signals on end, & the `GeneratedCodeVersion1` guard, per D3; verify with unit tests for each
      `bindings/calls` requirement.
- [x] 1.5 Add `./projects/doup_jsonrpc_ts/` to `task test:unit`'s `bun test` line (`taskfiles/test.yaml`) & a strict
      `tsc --noEmit -p projects/doup_jsonrpc_ts` step to `task lint` (D2), & document the package in its `README.md`;
      verify `task test:unit` runs the runtime's tests & `task lint` type checks it.

## 2. Bindings generator: `typescript` target

- [x] 2.1 Add the `typescript` target (`src/typescript.go`, `src/emit_ts.go`, templates under `src/templates/ts/`):
      protocol support, `validField`, the single `bindings.ts` file, identifiers & collisions, types, descriptors,
      handler interfaces, method tables, clients, `newComponent` & `newPeer`, the header & the document JSON, with its
      own, the globals' & `rpc` reserved, JSDoc comments & `@deprecated` tags, per D2; verify with Go unit tests in
      `src/emit_ts_test.go`, including a component named `Exports` failing as a collision, a deprecated method's tag,
      the version guard & unknown record members being dropped, & the missing-handler check in `newComponent` &
      `newPeer`.
- [x] 2.2 Reject `--package` with a non-`go` target as a usage error (exit 2) & list both targets in errors & usage;
      verify with unit tests & `tests/e2e/cli_test.go`.
- [x] 2.3 Generate TypeScript fixtures (`types`, `calls`, `plugin`) into `tests/gen-ts/` from the `generate` task (& add
      `tests/gen-ts/**` to its `generates:`), add `tests/gen-ts/tsconfig.json` (strict), add
      `./projects/doup_bindgen/tests/gen-ts/` to `test:unit`'s `bun test` line & its `tsc` step to `task lint`, add a
      freshness test, & `bun test` files driving the generated `types` & `calls` bindings over `@doup/jsonrpc`; verify
      with `task test:unit`, `task test:integration`, `tsc --noEmit -p tests/gen-ts` & `dprint check` reporting nothing
      on `tests/gen-ts/`.
- [x] 2.4 Add an e2e test running a Go peer against a TypeScript component under `bun run`, round tripping calls both
      ways with `_meta`; verify with `task test:e2e` for `doup_bindgen`.
- [x] 2.5 Document the target in `projects/doup_bindgen/README.md` (usage, file, type mapping, runtime); verify by
      reading it against `bindings/generator` & `bindings/types`.

## 3. TypeScript SDK (`@doup/plugin`)

- [x] 3.1 Create `projects/doup_plugin_ts` as package `@doup/plugin` with a `Taskfile.yaml` whose `generate` task writes
      `gen/{ecosystem,platform,notes}/bindings.ts` from `doup_plugin`'s documents (its `sources` those documents,
      `../doup_bindgen/{lib.go,cmd,src}` & `../doup_openrpc`'s, as `doup_plugin`'s Taskfile has, & `deps:
      [":openrpc:generate"]`), included in the root `Taskfile.yaml` as `plugin_ts`, & add its `package.json` to
      `init:bun`'s `sources`; verify with `task plugin_ts:generate` producing no diff on a second run.
- [x] 3.2 Implement `serveEcosystem`, `servePlatform` & `serveNotes` (missing method check, stdio, exit `0` on stdin
      end, optional methods defaulting to `Unsupported`), the console redirect & `logger` through `host.log` with trace
      context, the stdout & console guard from the SDK's import on, & `PluginError` with a constructor per kind, per D4,
      adding `./projects/doup_plugin_ts/` to `test:unit`'s `bun test` line & its `tsc` step to `task lint`; verify with
      `bun test` over an in-memory duplex against the generated peer, covering every `plugin-sdk/typescript` scenario, &
      `tsc --noEmit -p` in strict mode.
- [x] 3.3 Write `projects/doup_plugin_ts/README.md`, a guide to writing a TypeScript script plugin (a full example
      ecosystem script, inline dependencies, network rules (`network: false` allows only the SDK), the working dir
      `/doup/plugin` & the workspace at `/workspace`, logging & errors, & that a script ecosystem has no notes plugins),
      & link it from `doup_plugin`'s README & the root README; verify by reading it against `plugin-sdk/typescript`
      (task 5.4 checks its example runs).

## 4. Bot config: `script_runtimes`

- [x] 4.1 Add `ScriptRuntimes` to `DoupBotConfigFile` & `bot.schema.json`, with `TypeScriptImage()` defaulting to
      `docker.io/oven/bun:1-slim`, & the load-time check (an image with a `/` in its name, no range), per D7; verify
      with unit tests in `src/bot_test.go` & a load test of `DOUP_BOT_SCRIPT_RUNTIMES__TYPESCRIPT`.
- [x] 4.2 Document `script_runtimes` in `projects/doup_config/README.md` (what the image must contain: `bun` on its
      `PATH`, 1.1 or later) & any bot config example, & rewrite its sentence saying the module doesn't choose a runtime
      for a script (it now holds the admin's choice & its default, which the host runs); verify by reading.

## 5. Host: running TypeScript scripts

- [x] 5.1 Add `projects/doup_host/Taskfile.yaml` with a `generate` task bundling `@doup/plugin` into
      `gen/sdk/typescript/index.js`, with `deps: [":init:bun", ":plugin_ts:generate"]` & the internal `:` includes in it
      & in `doup_cli`'s Taskfile, include it in the root `Taskfile.yaml` as `host`, make `doup_cli`'s build depend on
      `:host:generate`, & exclude `projects/doup_host/gen/**` from dprint & mark it generated in `.gitattributes` (D5),
      the task running `scripts/bundle-sdk.ts` (a Crust CLI taking the output dir), which writes `index.js`,
      `package.json` & the generated `sdk.go` that embeds them; verify with `task host:generate` producing no diff on a
      second run & `dprint check` passing.
- [x] 5.2 Resolve scripts (D6): `ScriptSpec` in `PluginSpec`, `Digest` from the content, Python as
      `UnsupportedPluginError` saying it isn't supported yet, `ResolveUnlocked` passing scripts through, a non-absolute
      or unreadable script refused naming the plugin & path, & re-export what `lib.go` needs; verify with unit tests in
      `src/resolve_test.go`, one per refusal.
- [x] 5.3 Start script containers (D6): runtime image from the bot config, Bun entrypoint & command, working dir, the
      script & SDK files, the env, the spec's `Image` filled with the runtime image as it is loaded, & `Notes` of a
      script ecosystem failing as unknown without reading labels; verify with unit tests of the container spec &
      `src/notes_test.go`, & a test that the embedded bundle exports the three `serve*` functions.
- [x] 5.4 Add docker e2e tests in `tests/e2e/`: a script ecosystem using only `@doup/plugin` with `network: false`, the
      bundle's freshness (rebuilt into a temp dir & compared, Linux only), a script importing `yaml@2` through the proxy
      & its CA, with only protocol messages on stdout, one whose install is refused crashing with the reason, a platform
      script, an edited script not changing a loaded plugin, a runtime image that can't be pulled, & secrets & network
      rules applying, the first being the guide's example script (task 3.3); verify with `task test:e2e` for
      `doup_host`.
- [x] 5.5 Update `projects/doup_host/README.md` (script plugins, the bundle & its generate task); verify by reading.

## 6. `doup add` for scripts

- [x] 6.1 Export `ResolveScript(configDir, use)` from `doup_config`'s `lib.go`, built on `scriptResolver`, per D8;
      verify with unit tests in `projects/doup_config/src/repo_test.go` (inside, outside, symlinked out, missing, wrong
      extension).
- [x] 6.2 Let `addable` parse scripts & `Add` & `pinUnversioned` handle them (today they dereference `ref.Image`): add
      TypeScript scripts read from the config's dir with `ResolveScript`, present when the same file, rejected when
      another ecosystem or plugin in the request has its name, or when an image is named like a script ecosystem, &
      rejecting Python as not supported yet, per D8; verify with unit tests in `projects/doup_core/src/add_test.go`
      covering the `core/add` scenarios, & update the Add section of `projects/doup_core/README.md` (scripts accepted,
      present by the same file, the name rule, Python rejected).
- [x] 6.3 Update `doup add`'s help & `projects/doup_cli/README.md` (a script path is read from the config's dir, as
      `doup remove` reads it), & add CLI tests adding a script, with & without `--dir`; verify with
      `projects/doup_cli/cmd/add_test.go`.

## 7. Integration

- [ ] 7.1 Run `task tidy`, `task lint`, `task test:unit`, `task test:integration` & the e2e tests of the touched
      modules, & `CGO_ENABLED=0 go build ./...` in each touched Go module; verify every one passes.
