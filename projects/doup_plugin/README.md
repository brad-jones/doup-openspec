# doup_plugin

doup's plugin interfaces & a small SDK for writing plugins in Go. Each plugin role is an extended OpenRPC document
([ADR-0007](../../docs/decisions/0007-describe-the-plugin-interface-with-extended-openrpc.md)), ported from the Rust
version's WIT worlds, & a plugin is an OCI container speaking JSON-RPC over its stdio
([ADR-0002](../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)):

- [`ecosystem.openrpc.yaml`](ecosystem.openrpc.yaml): a plugin that knows a package ecosystem, eg: cargo or npm.
- [`platform.openrpc.yaml`](platform.openrpc.yaml): a plugin that knows a hosting platform, eg: GitHub.
- [`notes.openrpc.yaml`](notes.openrpc.yaml): a plugin that knows where release notes are published, eg: a forge's
  releases & changelogs, which an ecosystem plugin depends on.

The documents, their Go bindings & the SDK live in this lightweight module, apart from the host
([ADR-0024](../../docs/decisions/0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)). A Go plugin
depends on this module, [`doup_jsonrpc`](../doup_jsonrpc/) & `jsonrpc2` only. How a container is started, configured &
runs tools is [ADR-0025](../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md).

It is a library. The host's side of every interface is used by [`doup_host`](../doup_host/).

To write a plugin in TypeScript, as a single script in a repository, use the TypeScript SDK,
[`@doup/plugin`](../doup_plugin_ts/README.md), whose bindings are generated from these same documents.

## The interfaces

Every document speaks `stdio` + `content-length` + `json`, & every method passes its params by name. Each exports
`rpc.discover`, which the SDK's runtime answers. The host never calls it, so a plugin written without the SDK needn't
implement it.

### Ecosystem

The container is started on one workspace, mounted at `/workspace`: read-only for discovery & lookups, & a fresh
writable worktree for each update.

| Direction | Method              | Params                                 | Result             |
| --------- | ------------------- | -------------------------------------- | ------------------ |
| export    | `discoverDeps`      | none                                   | `Dependency[]`     |
| export    | `lookupVersions`    | `dependency: Dependency`               | `Versions \| null` |
| export    | `fetchReleaseNotes` | `dependency: Dependency`, `to: string` | `ReleaseNote[]`    |
| export    | `resolveSources`    | `dependency`, `versions`, optional     | `ReleaseSource[]`  |
| export    | `applyUpdates`      | `dependency: Dependency`, `to: string` | `null`             |
| import    | `host.version`      | none                                   | `string`           |
| import    | `host.log`          | `level`, `message`, `attributes?`      | (a notification)   |
| import    | `host.run`          | `request: RunRequest`                  | `RunOutput`        |

`host.run` runs a tool container to completion, only while the plugin handles `applyUpdates`. The tool gets the
workspace, the plugin's `/container-init` (read-only) & a `/container-cache` shared by the plugin's tools, runs as the
workspace's owner with no capabilities, & has the plugin's network. See the method's description for the details.

A note's `body` is null when the version was published but the plugin has no notes for it. The host then calls the
optional `resolveSources` with those versions, which returns sources: each names one of the plugin's notes plugins,
holds a source in the form that notes plugin documents (opaque to the host) & lists the versions it covers. The host
calls each source's notes plugin & fills the notes in. A plugin declares its notes plugins in its image, as labels
`dev.doup.notes.<name>=<image pinned by digest>`, eg: `--label dev.doup.notes.github=github@sha256:...` (a short name
expands to the official `notes-github`), or a local image ID (`sha256:...`) for one built locally.

### Platform

The container is started without any workspace.

| Direction | Method            | Params                                              | Result           |
| --------- | ----------------- | --------------------------------------------------- | ---------------- |
| export    | `createPr`        | `headBranch: string`, `content: PullRequestContent` | `PullRequest`    |
| export    | `updatePr`        | `number: integer`, `content: PullRequestContent`    | `PullRequest`    |
| export    | `closePr`         | `number: integer`, `comment: string \| null`        | `PullRequest`    |
| export    | `listOpenPrs`     | `headBranchPrefix: string`                          | `PullRequest[]`  |
| export    | `listClosedPrs`   | `headBranches: string[]`                            | `PullRequest[]`  |
| export    | `listNewPrs`      | `headBranchPrefix: string`, `since: string`         | `PullRequest[]`  |
| export    | `inspectBranches` | `headBranchPrefix: string`, optional                | `RemoteBranches` |
| import    | `host.version`    | none                                                | `string`         |
| import    | `host.log`        | `level`, `message`, `attributes?`                   | (a notification) |

`inspectBranches` is optional: a plugin that doesn't implement it answers `Unsupported`, or "method not found", which
the host treats alike.

### Notes

The container is started without any workspace, with the config, secrets & network of the ecosystem plugin that declared
it. The host calls it, never the ecosystem.

| Direction | Method              | Params                                 | Result           |
| --------- | ------------------- | -------------------------------------- | ---------------- |
| export    | `fetchReleaseNotes` | `source: object`, `versions: string[]` | `ReleaseNote[]`  |
| import    | `host.version`      | none                                   | `string`         |
| import    | `host.log`          | `level`, `message`, `attributes?`      | (a notification) |

It returns a note for each of `versions` it finds notes for at `source`, each version exactly as given, & leaves the
others out. A failure other than the notes being absent, eg: a rate limit, fails the call (`Http`, `InvalidResponse`).

### Config

There is no `configure` method. A plugin is configured by the env vars its container starts with, one per entry of its
`with`, named after the key upper-cased: `github_token: abc` is `GITHUB_TOKEN=abc`, `retries: 3` is `RETRIES=3` &
`draft: true` is `DRAFT=true`. The repo config's shared `with` is merged in, & the container has the usual env vars too,
so a plugin ignores any var it doesn't know. A plugin that can't use its config either writes why to stderr & exits
non-zero, or fails its calls with `InvalidConfig`.

### Errors

Each kind of plugin error is its own declared error, so callers match it with `errors.Is`. Every document declares the
same kinds with the same codes, so any role's errors match the re-exported `Err…` values.

| Kind                | Code   | Go                     | Data                       |
| ------------------- | ------ | ---------------------- | -------------------------- |
| `InvalidConfig`     | -32020 | `ErrInvalidConfig`     | `{ causes }`               |
| `InvalidInput`      | -32021 | `ErrInvalidInput`      | `{ causes }`               |
| `InvalidWorkspace`  | -32022 | `ErrInvalidWorkspace`  | `{ causes }`               |
| `NotFound`          | -32023 | `ErrNotFound`          | `{ causes }`               |
| `Http`              | -32024 | `ErrHTTP`              | `{ causes }`               |
| `InvalidResponse`   | -32025 | `ErrInvalidResponse`   | `{ causes }`               |
| `Io`                | -32026 | `ErrIo`                | `{ causes }`               |
| `Container`         | -32027 | `ErrContainer`         | `{ causes }`               |
| `Unsupported`       | -32028 | `ErrUnsupported`       | `{ causes }`               |
| `Other`             | -32029 | `ErrOther`             | `{ causes }`               |
| `RunNotPermitted`   | -32040 | `ErrRunNotPermitted`   | none                       |
| `RunInvalidRequest` | -32041 | `ErrRunInvalidRequest` | `{ problems }`             |
| `RunFailed`         | -32042 | `ErrRunFailed`         | `{ reason }`               |
| `RunExited`         | -32043 | `ErrRunExited`         | `{ code, stdout, stderr }` |

- Every export declares every plugin kind. A kind that makes no sense for a method is just never sent.
- `causes` are the messages of the error's causes, outermost first. The error's own message only describes its own
  context, eg: `failed to read Cargo.toml`.
- The `Run…` errors are `host.run`'s, ie: the host's answers to an ecosystem plugin.

### The stdout rule

A plugin writes nothing but JSON-RPC messages to its stdout: anything else breaks the framing & ends the connection. Its
diagnostics go to stderr, which the host logs at debug, or better through `host.log`. It exits once its stdin closes.

## Public API

The generated packages declare the same names, so `lib.go` re-exports them by one rule:

- Entry points carry their role: `EcosystemExports`, `EcosystemImports`, `EcosystemExportsClient`,
  `NewEcosystemComponent`, `NewEcosystemPeer` & `EcosystemDocumentJSON`, & likewise `Platform…` & `Notes…`.
- A type only one document declares keeps its name: `Dependency`, `Versions`, `ReleaseSource`, `RunRequest`,
  `PullRequest`, ….
- A type more than one declares carries its role: `EcosystemReleaseNote`, `NotesReleaseNote`, `EcosystemHostLogParams`,
  `PlatformPluginErrorData`, ….
- The errors are re-exported once, see [Errors](#errors).

The SDK adds:

| Function                                                                             | What it does                                                                                             |
| ------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------- |
| `ServeEcosystem(newExports)`, `ServePlatform(...)`, `ServeNotes(...)`                | Serves the plugin on stdio until stdin closes, then returns nil, or the connection's error.              |
| `EcosystemLogHandler(host, opts)`, `PlatformLogHandler(...)`, `NotesLogHandler(...)` | A `slog.Handler` sending each record as `host.log`. Only `opts.Level` & `opts.ReplaceAttr` are used.     |
| `NewError(kind, message, cause)`                                                     | An error of `kind`, eg: `ErrNotFound`, whose `causes` are `cause`'s unwrap chain, to answer a call with. |
| `Causes(err)`                                                                        | The messages of `err`'s unwrap chain, outermost first, as `NewError` puts them.                          |

The log handler maps slog's levels onto `debug`, `info`, `warn` & `error`, rounding down between them, & groups onto
nested attributes. It sends each record with its own ctx, so a record logged with the ctx of the call being handled
carries that call's trace context ([ADR-0012](../../docs/decisions/0012-plugins-log-through-a-host-log-notification.md),
[ADR-0015](../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md)).

### A minimal ecosystem plugin

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

func main() {
	if err := doupplugin.ServeEcosystem(func(host doupplugin.EcosystemImports) doupplugin.EcosystemExports {
		return &npm{
			host:     host,
			logger:   slog.New(doupplugin.EcosystemLogHandler(host, nil)),
			registry: os.Getenv("REGISTRY"), // with: { registry: ... } in the repo config
		}
	}); err != nil {
		slog.Error("serving failed", "err", err) // Diagnostics go to stderr, never stdout.
		os.Exit(1)
	}
}

type npm struct {
	host     doupplugin.EcosystemImports
	logger   *slog.Logger
	registry string
}

func (p *npm) DiscoverDeps(ctx context.Context) ([]doupplugin.Dependency, error) {
	manifest := filepath.Join("/workspace", "package.json")
	if _, err := os.ReadFile(manifest); err != nil {
		return nil, doupplugin.NewError(doupplugin.ErrIo, "failed to read package.json", err)
	}
	p.logger.InfoContext(ctx, "found a manifest", "manifest", "package.json") // Carries the call's trace context.
	return []doupplugin.Dependency{}, nil                                     // Never nil: a null isn't an array.
}

func (p *npm) LookupVersions(context.Context, doupplugin.LookupVersionsParams) (*doupplugin.Versions, error) {
	return nil, nil // Up to date.
}

func (p *npm) FetchReleaseNotes(context.Context, doupplugin.EcosystemFetchReleaseNotesParams,
) ([]doupplugin.EcosystemReleaseNote, error) {
	return []doupplugin.EcosystemReleaseNote{}, nil
}

func (p *npm) ResolveSources(context.Context, doupplugin.ResolveSourcesParams) ([]doupplugin.ReleaseSource, error) {
	return nil, doupplugin.NewError(doupplugin.ErrUnsupported, "npm has no notes plugins", nil) // Optional.
}

func (p *npm) ApplyUpdates(ctx context.Context, params doupplugin.ApplyUpdatesParams) error {
	_, err := p.host.HostRun(ctx, doupplugin.HostRunParams{Request: doupplugin.RunRequest{
		Image:   "docker.io/library/node:22-slim",
		Command: []string{"npm", "install", params.Dependency.Name + "@" + params.To},
	}})
	if err != nil {
		return doupplugin.NewError(doupplugin.ErrContainer, "npm install failed", err)
	}
	return nil
}
```

It is compiled as `Example_ecosystemPlugin` in [`tests/example_test.go`](tests/example_test.go).

The host checks every answer against its method's result schema, & fails a call that doesn't match. Go's `nil` slice
encodes as `null`, which isn't an array, so return an empty slice, never `nil`, for an array result.

## Generated code

`gen/ecosystem`, `gen/platform` & `gen/notes` are generated by [`doup_bindgen`](../doup_bindgen/) from the three
documents & committed. Regenerate them after changing a document with:

```sh
pixi run -- task plugin:generate
```

Never edit them by hand. `tests/` fails when they are stale.

## Tests

- `src/`: the log handler (levels, groups, attributes, & a record's trace context reaching the host over `net.Pipe`),
  `NewError`'s causes, serving ending on EOF, & a notes plugin logging through `NotesLogHandler`.
- `tests/`: the bindings' freshness; that every document declares the same plugin errors, `host.version` & `host.log`,
  that the notes document imports no `host.run`, & that every method passes params by name; that every example matches
  its method's schemas, & round trips between generated peers & components over `net.Pipe`.
