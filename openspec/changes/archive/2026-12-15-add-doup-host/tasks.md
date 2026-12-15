# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to record **ADR-0024, "Define the plugin interfaces in a lightweight `doup_plugin`
      module"**, per design D1, D2, D3 & D13. It covers the ecosystem & platform documents ported from the WIT worlds,
      one declared error per kind, & the Go bindings & SDK kept apart from the host. Its options are: in `doup_host`, a
      module per document, or `doup_plugin`. Verify `pixi run -- dprint check docs/decisions/*.md` passes.
- [x] 1.2 Use the `adr` skill to record **ADR-0025, "A plugin container serves one workspace, is configured by env vars
      & runs tools through `host.run`"**, per design D7, D8, D9, D10 & D13. It covers one container per workspace
      (read-only for discovery, fresh & writable per update, one update at a time), config as env vars (upper cased
      snake_case keys, scalar values) rather than a `configure` call or a mounted file, noting that a disabled proxy
      puts real secrets in a plugin's env, & tools only during an update, in the plugin's sandbox & session, gone before
      the update returns. Its options are drawn from doup-bun, doup-go & the Rust version. Verify `dprint check` passes.
- [x] 1.3 Use the `adr` skill to amend [ADR-0004](../../../docs/decisions/0004-container-runtime-behind-a-strategy.md)
      in place: the intent based API also has direct sandboxes (a route out of their own, no gateway), for a disabled
      proxy, linking this change. Verify `dprint check` passes.
- [x] 1.4 Use the `adr` skill to amend [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md) in
      place, per design D12 & D13. More Information says that a disabled proxy gives plugins direct sandboxes & real
      secrets. The proxy's safeguards then don't apply, & separation between plugins rests on the runtime's network
      isolation. Add ADR-0024 & ADR-0025's rows to `docs/decisions/README.md`. Verify `dprint check` passes & the
      index's titles match the ADRs'.

## 2. Additions to existing modules

- [x] 2.1 In `doup_config`, export `SecretRefNames(value any) []string` (sorted, unique) & `ReplaceSecretRefs(value any,
      replace func(name string) (string, error)) (any, error)` over the existing parser, per design D7 (D-config).
      `ReplaceSecretRefs` works on a deep copy. Re-export both from `lib.go` & document them in the README's secret
      references section. Verify unit tests cover several references per string, nesting, `$${secret:` escapes, a
      `replace` error, & that the argument is unchanged after concurrent calls under `-race`.
- [x] 2.2 In `doup_config`, tighten a plugin's `with` & the shared `with`, per design D16 & the `config/repo-config`
      delta: in `repo.schema.json` (properties of snake_case keys, scalar values, no nulls), the Go field docs & the
      README's repo config & environment variable sections, with every example still valid. Keep merging the shared
      `with` key by key. Verify unit & integration tests cover each `config/repo-config` delta scenario ("Scalar plugin
      config", "Nested plugin config", "Null value", "Key not snake_case", "Shared key applied" & "Shallow merge"), that
      `DOUP_REPO_*` env overrides of `with` still work, & that `pixi run -- task test` still passes for `doup_config`.
- [x] 2.3 In `doup_openrpc`, add `Method.CheckResult(value any) []Problem` & `Method.CheckParam(name string, value any)
      []Problem` over the schemas it already compiles, per design D15. Re-export them through `lib.go` & document them
      in the README. Verify unit tests cover each `interface-description/loading` scenario of the delta spec, plus a
      `$ref` into components, a nullable member & a null-only result accepting only null.
- [x] 2.4 In `doup_sandbox`, export `Process.Finished() <-chan struct{}` (the existing internal `finished`), per design
      D15. Document it beside `Done` & `Wait` in the README. Verify a fake strategy unit test shows `Output` got a last
      line without a newline before `Finished` closed, & `tests/containers_test.go` covers "Last line delivered".
- [x] 2.5 In `doup_sandbox`, add `SandboxSpec.Direct`, per design D12. `Direct` with a `Gateway` is an
      `*InvalidSpecError`. Pass a `direct` flag through the strategy's `newNetwork`. Docker creates a non-internal
      `bridge` network that keeps the default gateway mode, with the usual labels. Verify unit tests cover the invalid
      description & the Docker network options (not `Internal`, no `isolated` gateway mode).
- [x] 2.6 Add `doup_sandbox` integration tests for "Direct sandbox reaches the network", "Direct sandbox stays apart",
      "Direct with the gateway", "Capabilities still dropped" & the modified "Host unreachable" & "Offline sandbox".
      Document direct sandboxes in the README's gateway & sandboxes section. Verify `pixi run -- task test:integration`
      passes for `doup_sandbox`.

## 3. `doup_plugin`: the interfaces & the SDK (`plugin-interface/*`)

- [x] 3.1 Create `projects/doup_plugin` (`go mod init github.com/brad-jones/doup-openspec/projects/doup_plugin`) & its
      tests module `projects/doup_plugin/tests` (requiring the parent through a `replace`), & register both with `go
      work use`, per design D1. Verify `go work edit -json` lists both.
- [x] 3.2 Write `ecosystem.openrpc.yaml`, per design D2. It holds the `protocol` object, `discoverDeps`,
      `lookupVersions`, `fetchReleaseNotes`, `applyUpdates` & `rpc.discover` exported, & `host.version`, `host.log` &
      `host.run` imported. It has the WIT records as camelCase schemas with the WIT's docs as descriptions, every plugin
      error kind & the four `host.run` errors with their codes & data, & an example per method. Verify
      `doupopenrpc.Load` reads it with no problems.
- [x] 3.3 Write `platform.openrpc.yaml`, per design D2: `createPr`, `updatePr`, `closePr`, `listOpenPrs`,
      `listClosedPrs`, the optional `inspectBranches` & `rpc.discover` exported, & `host.version` & `host.log` imported.
      It shares the ecosystem document's plugin errors & `host.*` definitions verbatim. Verify `doupopenrpc.Load` reads
      it with no problems.
- [x] 3.4 Add a `generate:doup_plugin` task to `Taskfile.yaml` (depending on `generate:doup_openrpc`, with both
      documents as `sources` & `gen/**` as `generates`). It runs `doup_bindgen --target go` into `gen/ecosystem` &
      `gen/platform`. Commit the output. Verify the task runs with no warnings & a second run gives no diff.
- [x] 3.5 Write `lib.go`, re-exporting both packages by design D3's naming rule (role-prefixed entry points & shared
      names, unique types as is, errors once). Verify `CGO_ENABLED=0 go build ./...` & `go vet` pass in the module.
- [x] 3.6 Add the SDK in `src/`: `ServeEcosystem` & `ServePlatform`, `EcosystemLogHandler` & `PlatformLogHandler`, &
      `NewError(kind, message, cause)`, per design D3. Re-export them. Verify unit tests cover level mapping, groups &
      attributes, a record logged with a handler's ctx carrying its `traceparent` to a peer over `net.Pipe` ("Logging
      while handling a call"), `NewError`'s causes, & serving ending cleanly on EOF ("Served by the SDK").
- [x] 3.7 In `tests/`, add a freshness test (as `doup_proxy`'s) & a consistency test. The consistency test checks both
      documents declare identical plugin errors & `host.version` & `host.log`, & every method passes params by name. Add
      a test round tripping every method's examples between generated peers & components over `net.Pipe`. It covers
      "Discover", "Params by name", "Error with causes" & "Host version". Verify `pixi run -- task test` passes for both
      modules.
- [x] 3.8 Write `projects/doup_plugin/README.md`: what it is & the ADRs it implements, both interfaces in tables, error
      kinds & codes, the SDK with a minimal Go ecosystem plugin, the stdout rule, & how `gen/` is regenerated. Verify
      `dprint check` passes & the example compiles as an `Example` test.

## 4. `doup_host` scaffolding & fixtures

- [x] 4.1 Create `projects/doup_host` & `projects/doup_host/tests` (requiring `doup_host`, `doup_plugin`,
      `doup_sandbox`, `doup_proxy` & `doup_config` through `replace`s), & register both with `go work use`. Run `pixi
      run -- task tidy` once code imports them. Add a README with its purpose & a layout table, which later groups fill
      in. Verify `go work edit -json` lists both, & `go mod why google.golang.org/grpc` finds no path.
- [x] 4.2 Add `tests/fixture/main.go`: one Go plugin on `doup_plugin` serving the role given as its argument, with the
      behaviours listed in design D14 driven by its env vars & dependency names. Add `tests/helpers_test.go`: a daemon
      check (skip, or fail when `CI` is set), a runtime per test asserting nothing labelled with its session is left, &
      `TestMain` building the fixture (`CGO_ENABLED=0`, linux, host arch) into `doup-host-fixture-ecosystem:test` &
      `doup-host-fixture-platform:test` with the docker CLI. Verify `go vet` passes & the images build.

## 5. Resolving plugins (`host/plugins`)

- [x] 5.1 Add `src/resolve.go` & `src/errors.go`: `PluginSpec` (with `LogValue` redacting `With`), `Resolve`,
      `*NotLockedError` & `*UnsupportedPluginError`, per design D5. Re-export them. Verify unit tests cover "Locked
      range", "Pinned digest", "Not locked" (message names `doup lock`) & "Script plugin".

## 6. Telemetry foundations (`host/telemetry`)

- [x] 6.1 Add `src/telemetry.go`, per design D11. It holds the span helpers (`plugin.start`, `plugin.<method>`,
      `plugin.run`), `_meta` injection & extraction with the W3C propagator, the `host.log` handler (level mapping with
      unknown levels at info, attributes, `plugin` tag, the extracted span context), stderr line logging, & the per
      plugin masker over strings at any depth. Verify unit tests with an in-memory span exporter & a capturing slog
      handler cover "Trace context received", "Logs of concurrent calls", "Log without trace context", "Unknown level" &
      "Stderr line", & that masking covers messages, nested attributes, stderr lines & error causes.

## 7. The host & the proxy (`host/proxy`)

- [x] 7.1 Add `src/host.go`: `Options` (defaults for `Version`, `CacheDir`, `TempDir` & `IDToken`), `New` & `Close`,
      with the private `0700` temp dir per host. Add `src/proxy.go`: starting the proxy on demand behind a mutex, the
      gateway spec, `NewPeer`, `Initialize`, the imports (`HostLog`, `HostRequest` by session, `HostIDToken`), exit
      monitoring into a remembered `*ProxyError`, & closing, per design D6. Re-export the public types. Verify unit
      tests drive it against an in-process `doupproxy.New` over `net.Pipe`. They cover initialize params from the bot
      config (cache on, off & limits), report logging levels, & that every error returned to the proxy is a
      `*doupjsonrpc.Error`.
- [x] 7.2 Add `src/idtoken.go`, the GitHub Actions ID token source, per design D6. Verify unit tests against `httptest`
      cover "GitHub Actions" (audience escaped, bearer token sent, `value` read) & "No source", & that no error holds a
      token.
- [x] 7.3 Add integration tests for "Started once", "Not needed", "Default image" (version `0.0.0-dev`), "Configured
      image", "Reused" (two hosts sharing a cache dir) & "Proxy gone" (killing the gateway). Document the proxy,
      `Options` & ID tokens in the README. Verify they pass against the daemon after `pixi run -- task
      build:doup_proxy:image`.

## 8. A plugin's network (`host/proxy`)

- [x] 8.1 Add `src/network.go`, per design D7. It picks the sandbox kind & session from D7's table, with
      `*OIDCNeedsProxyError`. It opens the session with the referenced secrets only, mapping config secrets (a value &
      all five OIDC providers) onto `doupproxy` types. It replaces references with `ReplaceSecretRefs`, builds the proxy
      env & CA file, & the plugin's masker. `LoadEcosystem` & `LoadPlatform` use it, & `Close` closes the session then
      the sandbox. Verify unit tests cover every row of D7's table, "Unreferenced secret", "Placeholder in config",
      "Escaped reference", the env list & the mapping of every secret kind.
- [x] 8.2 Add integration tests, against an HTTP server on every host interface allowed by IP, for "Plugin rules
      enforced", "Plugin opts out of the cache", "Placeholder swapped on the way out", "HTTPS through the proxy",
      "Offline plugin", "Direct plugin", "OIDC without the proxy", "Same config loaded twice" & "Two plugins". Document
      a plugin's network in the README. Verify they pass against the daemon.

## 9. Plugin containers & calls (`host/plugins`)

- [x] 9.1 Add `src/container.go`, per design D7 & D8: the config env from D7 (names, value encoding, proxy env after
      it), the container spec for each role, scratch dirs with D8's permissions, the stderr tail ring buffer, the single
      terminal state on `Process.Finished`, & `Close`. Add `src/plugin.go` with `Ecosystem.Start` & `Platform.Start`,
      which return once the container is running. Verify unit tests cover the env names & values (strings, numbers,
      booleans, `$${secret:`), that proxy vars win over a `with` key such as `https_proxy`, & D8's dir modes.
- [x] 9.2 Add `src/calls.go`, per design D9: raw calls with `_meta`, `CheckResult` against the role's document (loaded
      once), decoding into `doup_plugin` types, every row of D9's error mapping with masking (method not found as
      unsupported), `IsUnsupported`, & `ApplyUpdates`'s `ErrReadOnlyWorkspace`, `ErrUpdateInProgress` &
      abandon-closes-the-container rule. Add the typed methods of `EcosystemContainer` & `PlatformContainer`. Verify
      unit tests with a fake plugin over `net.Pipe` cover each mapping row, "Missing required member", "Non-null result
      where null is declared" & "Undeclared error".
- [x] 9.3 Add integration tests for every other `host/plugins` scenario: "Read-only workspace", "Writable workspace",
      "Update on a read-only container", "No workspace", "Env var names & values", "Unknown var", "Config as env vars",
      "Config rejected", "Wrong kind of plugin", "Not found", "Optional method unsupported", "Malformed result", "Plugin
      exits mid-call", "Last words without a newline" (run with `-count=20`), "Concurrent calls", "Overlapping updates",
      "Cancelled update", "Close a plugin" & "Close the host". Document plugins, containers, calls, errors & concurrency
      in the README. Verify they pass against the daemon.

## 10. Tools (`host/tools`)

- [x] 10.1 Add `src/run.go`, per design D10: the update slot (admit under its lock, cancel at the update's end, await
      admitted tools before `ApplyUpdates` returns), request validation, the run spec (mounts, owner, no capabilities,
      env order, CA), the plugin's tool cache dir, & the outcome mapping, all returning `*doupjsonrpc.Error`. Verify
      unit tests cover validation ("Empty command" & every other problem), env ordering, & the slot under `-race`
      (admitted tools awaited, late `host.run` refused).
- [x] 10.2 Add integration tests for "During discovery", "After the update", "Tool run", "Placeholder in a tool", "Proxy
      env can't be overridden", "Offline plugin's tool", "Script from the scratch dir", "Cache shared between tools",
      "Cache hidden from the plugin", "Workspace owned by another user", "Files keep their owner", "Success", "Tool
      exits non-zero", "Image can't be pulled" & "Update ends first". Document `host.run` in the README. Verify they
      pass against the daemon.

## 11. Telemetry end to end (`host/telemetry`)

- [x] 11.1 Add integration tests with an in-memory span exporter & a capturing slog handler. They cover "Failed call",
      "Denied request", "Direct plugin's config" & "Secret echoed by a plugin", & check that no record or span holds a
      plugin's config or a tool's output. Document telemetry in the README. Verify they pass against the daemon.

## 12. Verification

- [x] 12.1 Run `pixi run -- task lint` (tidy check, golangci-lint & dprint over every module) & `pixi run -- task test`.
      Verify both pass.
- [x] 12.2 Run `CGO_ENABLED=0 go build ./...` in `doup_plugin`, `doup_host`, `doup_sandbox`, `doup_openrpc` &
      `doup_config`, & cross-build `doup_host` for `darwin` & `windows`. Verify all succeed.
- [x] 12.3 Run `pixi run -- openspec validate add-doup-host --strict`, & check every scenario of the delta specs is
      named in, or commented on, a test. Verify validation passes.

## Workflow follow-up

- Archive the change once implemented & reviewed, after checking ADR-0024 & ADR-0025 are recorded, the ADR-0004 &
  ADR-0006 amendments are in, & the ADR index is current.
