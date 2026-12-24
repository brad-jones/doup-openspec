# Proposal

## Why

Script plugins (`use: ./.doup/ecosystems/apm.ts`) are parsed by config but the host refuses them ("script plugins are
not supported yet"), so the cheap, single-file escape hatch
[ADR-0010](../../../docs/decisions/0010-script-plugins-declare-dependencies-inline.md) promises doesn't exist yet. Issue
#36 asks for it end to end. Its owner scoped it as "the pattern implemented with TypeScript first, followed by Python",
with the runtime image set by the bot admin, so this change delivers TypeScript.

## What Changes

- **Bindings generator**: a `typescript` target. It emits one module per document: types, a handler interface per side,
  & a component & a peer that check every value against its type as it is decoded or encoded. It builds on the
  target-neutral model of
  [ADR-0022](../../../docs/decisions/0022-map-json-schema-to-native-types-with-our-own-mapper.md) & a new hand-written
  TypeScript runtime
  ([ADR-0021](../../../docs/decisions/0021-generated-bindings-import-a-per-language-runtime-library.md)) that wraps
  `vscode-jsonrpc` ([ADR-0008](../../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md)).
- **TypeScript plugin SDK** (`@doup/plugin`): generated bindings for the ecosystem, platform & notes documents, plus
  `serveEcosystem`, `servePlatform` & `serveNotes`. It also routes `console` to `host.log` with the call's trace
  context, keeping standard output for the protocol, & has a helper for the declared plugin errors. A script author only
  implements the methods.
- **Host**: a `.ts`, `.mts`, `.js` or `.mjs` script plugin runs in a Bun runtime container. The script & the host's own
  copy of the SDK are written into it, & the script's inline dependencies (Bun's versioned imports) are installed
  through the proxy as it starts. Every sandbox, proxy & config guarantee of image plugins still holds. A Python script
  still fails, now saying Python script plugins are not supported yet.
- **Bot config**: `script_runtimes.typescript` sets the image TypeScript scripts run in, eg: one pinned by digest. It
  defaults to `docker.io/oven/bun:1-slim`.
- **`doup add`**: adds a TypeScript script plugin as an ecosystem, written relative to the repo config & never locked,
  instead of rejecting every script.

Out of scope, as follow-ups: Python script plugins (a `python` bindings target, a runtime & SDK, & a `uv` runtime
image), & publishing `@doup/plugin` to a registry so editors can type check scripts.

## Capabilities

### New Capabilities

- `host/script-plugins`: how the host runs a script plugin: which runtime image, what is written into its container, how
  its dependencies are installed, what identifies it, & which languages it refuses.
- `plugin-sdk/typescript`: what the TypeScript SDK gives a script author: serving a role on standard input & output,
  typed handlers, logging through the host, declared errors & a clean standard output.

### Modified Capabilities

- `bindings/generator`: adds the `typescript` target, its protocols, file, identifiers & formatting. The package name
  option becomes Go only.
- `bindings/types`: adds how each row of the type mapping becomes a TypeScript type, & that TypeScript bindings check
  values at run time.
- `host/plugins`: drops "Script plugins are not supported yet", & limits "only run locked images" & "notes plugins come
  from the image's labels" to image plugins.
- `config/bot-config`: adds script runtime images.
- `core/add`: a TypeScript script can be added. Python scripts are still rejected.
- `cli/add`: `doup add ./x.ts` adds a script plugin rather than failing.
- `core/pull-requests`: a fingerprint records a plugin's digest, which for a script is its content's.

## Impact

- New Bun workspace projects: `projects/doup_jsonrpc_ts` (`@doup/jsonrpc`, the runtime) & `projects/doup_plugin_ts`
  (`@doup/plugin`, the SDK), with `vscode-jsonrpc` (& `@doup/plugin` on `@doup/jsonrpc`) as their only dependencies,
  tested with `bun test`.
- `projects/doup_bindgen`: a TypeScript emitter, its tests & generated TypeScript fixtures.
- `projects/doup_host`: a script path in `Resolve` & container start, & a committed SDK bundle in `gen/` (with a new
  `Taskfile.yaml` & `generate` task) that `doup_cli`'s build depends on.
- `projects/doup_config`: the `script_runtimes` bot config & its schema. `projects/doup_core` & `projects/doup_cli`:
  add.
- Docs: READMEs, a guide to writing a TypeScript script plugin, & two new ADRs.

### Assumptions (made unattended, for a human to confirm)

- TypeScript first, Python later, as the issue's owner commented. A Python script is refused with a clear error.
- The SDK ships inside doup & is written into each script's container, rather than published to npm. It always matches
  the host & needs no release credentials. Publishing types for editors is a follow-up.
- The default runtime image is `docker.io/oven/bun:1-slim` (a tag, not locked), as the owner wants bot admins to choose
  & pin the image themselves.
- A script plugin's identity, used where an image plugin's digest is (eg: pull request fingerprints), is the SHA-256 of
  the script's content.
- A script may leave out the methods its role's document calls optional (`resolveSources`, `inspectBranches`), which
  then answer "unsupported". Every other method must be implemented, as for Go plugins.
- `doup add` rejects a script whose name is already another ecosystem's, asking for it to be added by hand with an `id`,
  rather than reporting it as present.
- A script ecosystem has no notes plugins, as those are declared by an ecosystem image's labels, so its release notes
  come only from the script itself. Letting a script ecosystem name notes plugins (eg: by image in its config) is a
  follow-up.
