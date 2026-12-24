# doup_host

The doup plugin host: it turns config into running plugins. It joins up the building blocks:

- [`doup_config`](../doup_config/): a repo config's plugins, the lock file & the bot config's secrets, network & proxy;
- [`doup_plugin`](../doup_plugin/): the ecosystem & platform interfaces & their Go bindings;
- [`doup_proxy`](../doup_proxy/): the shared proxy, driven over its stdio;
- [`doup_sandbox`](../doup_sandbox/): the container runtime.

Plugins are OCI containers speaking JSON-RPC over their stdio
([ADR-0002](../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)), reaching the network only
through one shared proxy, in a session of their own
([ADR-0005](../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md),
[ADR-0006](../../docs/decisions/0006-share-one-proxy-across-plugins.md),
[ADR-0023](../../docs/decisions/0023-control-the-proxy-with-json-rpc-over-its-stdio.md)). A container serves one
workspace, is configured by env vars & runs tools through `host.run`
([ADR-0025](../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)). This module
maps config types onto proxy types, so neither of those depends on the other
([ADR-0018](../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)).

It is a library. The update flow & the CLI use it, & deal in typed calls only.

## Layout

| Path                  | What it holds                                                                                                        |
| --------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `lib.go`              | The public API, re-exported from `src`.                                                                              |
| `src/host.go`         | `Host`, `Options`, `New` & `Close`, & the host's private dir.                                                        |
| `src/resolve.go`      | `PluginSpec`, `Resolve` & `ResolveUnlocked`: a plugin & the lock file become an image pinned by digest, or a script. |
| `src/script.go`       | A script plugin's container: its runtime's command, the script & the SDK written into it.                            |
| `src/proxy.go`        | Starting the proxy on demand as the gateway, driving it, & the imports it calls.                                     |
| `src/idtoken.go`      | GitHub Actions' OIDC ID tokens, the default `Options.IDToken`.                                                       |
| `src/network.go`      | A plugin's sandbox kind, proxy session, secrets & placeholders, config env vars, proxy env & CA.                     |
| `src/plugin.go`       | `Ecosystem` & `Platform`, loaded plugins, & `Workspace` with its observers.                                          |
| `src/container.go`    | Starting a plugin's container, its stderr, its end & closing it, & the host's imports it calls.                      |
| `src/calls.go`        | The typed methods of `EcosystemContainer`, `PlatformContainer` & `NotesContainer`, answers checked & errors mapped.  |
| `src/notes.go`        | An ecosystem's notes plugins: their labels, & each loaded & started once, when first asked for.                      |
| `src/run.go`          | `host.run`: the update slot, request checks & running a tool, reporting & logging its output.                        |
| `src/lines.go`        | Cleaning a tool's output lines of terminal control sequences.                                                        |
| `src/telemetry.go`    | Spans, trace context in `_meta`, plugins' logs & stderr, & masking secrets.                                          |
| `src/errors.go`       | The errors.                                                                                                          |
| `tests/e2e/`          | End to end tests against a real Docker daemon & the real proxy image.                                                |
| `tests/e2e/fixture/`  | The plugin the e2e tests run, built into one image per role.                                                         |
| `gen/sdk/typescript/` | The TypeScript plugin SDK, bundled by `task host:generate` & embedded, see [Script plugins](#script-plugins).        |
| `scripts/`            | `bundle-sdk.ts`, which `task host:generate` runs.                                                                    |

## Usage

```go
host, err := douphost.New(ctx, douphost.Options{
	Runtime: rt,      // a *doupsandbox.Runtime, owned & closed by the caller after the host
	Bot:     bot,     // the merged *doupconfig.DoupBotConfigFile
	Version: "1.2.3", // answered to host.version, & the default proxy image's tag
	Logger:  logger,
})
defer host.Close(context.WithoutCancel(ctx))

spec, err := douphost.Resolve(repoPlugin, lock) // fails unless the image is pinned by digest
eco, err := host.LoadEcosystem(ctx, spec)       // its sandbox & proxy session
defer eco.Close(context.WithoutCancel(ctx))

c, err := eco.Start(ctx, douphost.Workspace{Dir: clone, ReadOnly: true})
deps, err := c.DiscoverDeps(ctx)
versions, err := c.LookupVersions(ctx, deps[0])
c.Close(ctx)

// A fresh, writable container per update. Observer & LogAttrs are optional, see `host.run`.
u, err := eco.Start(ctx, douphost.Workspace{Dir: worktree, Observer: observer, LogAttrs: attrs})
err = u.ApplyUpdates(ctx, deps[0], versions.Next)

plat, err := host.LoadPlatform(ctx, platformSpec)
p, err := plat.Start(ctx)
prs, err := p.ListOpenPrs(ctx, "doup/")
```

The host, plugins & containers are safe for concurrent use. Close containers, then plugins, then the host: closing a
parent closes its children, & anything closed fails later calls with `ErrClosed`.

### Options

| Field      | Default                          | What it is                                                          |
| ---------- | -------------------------------- | ------------------------------------------------------------------- |
| `Runtime`  | required                         | Runs every container.                                               |
| `Bot`      | an empty bot config              | Secrets, bot-wide network rules & the proxy's settings.             |
| `Version`  | `0.0.0-dev` (`DefaultVersion`)   | `host.version`'s answer, & the default proxy image's tag.           |
| `CacheDir` | `<os.UserCacheDir()>/doup/proxy` | The proxy's response cache, kept between runs.                      |
| `TempDir`  | `os.TempDir()`                   | Where the host's private dir is made. Docker Desktop must share it. |
| `IDToken`  | `GitHubActionsIDToken(nil)`      | OIDC ID tokens for the proxy's OIDC secrets.                        |
| `Logger`   | discarded                        | The logs of the host, its plugins & the proxy.                      |

## Resolving plugins

`Resolve(plugin, lock)` turns a repo config's plugin into a `PluginSpec`: its name, image, config (`with`, the shared
`with` merged in) & network. A plugin only runs an image pinned by digest
([ADR-0017](../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)):

- a `use` pinned to a digest runs as is;
- any other image runs `<repository>@<digest>` from its lock file entry, the tag dropped. Without one (or without a lock
  file) it fails with a `*NotLockedError` naming the plugin & saying to run `doup lock`;
- a TypeScript script plugin is read as it is resolved, see [Script plugins](#script-plugins), & a Python one fails with
  an `*UnsupportedPluginError`, as Python scripts aren't supported yet. A script that loading a config didn't resolve to
  an absolute path, or that can't be read, fails naming the plugin & the path.

A `PluginSpec` may also be built by hand, eg: with a local image in tests. Only `Resolve` enforces locking. Its
`LogValue` leaves the config out. Its `Digest` is the digest its `Image` is pinned to, which identifies exactly what the
plugin runs, eg: for doup's pull request fingerprints.

### Script plugins

A TypeScript or JavaScript script plugin (`.ts`, `.mts`, `.js` or `.mjs`) runs in a Bun runtime container
([ADR-0067](../../docs/decisions/0067-run-typescript-script-plugins-with-bun-and-the-sdk-the-host-supplies.md)). How to
write one is [`@doup/plugin`'s guide](../doup_plugin_ts/README.md).

- `Resolve` reads the script into `PluginSpec.Script` (its file name, content & language), so what runs is what was
  read, & sets `Digest` to `sha256:` & the SHA-256 of its content. It is never locked. `Image` is empty until the plugin
  is loaded, when it becomes the bot config's `script_runtimes.typescript`, by default `docker.io/oven/bun:1-slim`
  (`doupconfig.DefaultTypeScriptRuntime`), so spans & logs name the image it runs in. The image is pulled when missing,
  & a failed pull fails the start, naming the plugin & the image.
- Each container runs `bun run --install=fallback /doup/plugin/<file>` from `/doup/plugin` (`ScriptDir`), with the
  script written in at `/doup/plugin/<file>` & the SDK at `/doup/node_modules/@doup/plugin/` (`package.json` &
  `index.js`), so the script imports `@doup/plugin` from the host itself, & `--install=fallback` still installs its
  inline, versioned imports (eg: `yaml@2`) through the proxy as it starts. `BUN_INSTALL_CACHE_DIR` is in `/tmp`, as an
  ecosystem's container runs as the workspace's owner. Everything else, the sandbox, session, env, workspace, calls &
  crash handling, is an image plugin's.
- A script ecosystem declares no notes plugins: `Notes` fails with an `*UnknownNotesPluginError` whose `Script` is set,
  without reading any labels.
- The SDK is `gen/sdk/typescript/`: `index.js`, `@doup/plugin` bundled with `@doup/jsonrpc` & vscode-jsonrpc, its
  `package.json`, & `sdk.go`, which embeds both. `pixi run -- task host:generate` regenerates it from
  `projects/doup_plugin_ts` (with `scripts/bundle-sdk.ts`), & `task cli:build` depends on it. Never edit it. dprint
  leaves it alone, & an end to end test fails when it is stale.

### Unlocked local images

`host.ResolveUnlocked(ctx, plugin, lock)` is `Resolve` for trying out a plugin image built locally & never pushed, eg:
`doup update --local` with unlocked images allowed. Only a plugin that `Resolve` refuses as not locked, whose `use` has
an exact tag, is treated differently: it runs the image the runtime already has under that tag, by its local image ID
(`sha256:...`, see `doupsandbox.Runtime.LocalImage`), which is also its `Digest`. That image is never pulled. A range,
or a tag the runtime doesn't have, still fails with the `*NotLockedError`, & a locked plugin still runs its locked
digest.

## The proxy

The proxy starts when the first plugin that needs it is loaded, ie: one with network access while the proxy isn't
disabled, & never otherwise. It runs as the runtime's gateway, reached by plugins as `doup-proxy:3128`:

- **Image**: the bot config's `proxy.image`, else the official proxy image pinned by the digest this doup was built
  with, `ghcr.io/brad-jones/doup-openspec/proxy@<digest>`. CI pushes the image & sets the digest when building doup
  (`task cli:build` with `PROXY_DIGEST`, which is `-X`'d into the unexported `proxyDigest` of `src`). A build without
  one runs `ghcr.io/brad-jones/doup-openspec/proxy:<Options.Version>` instead. The default version, `0.0.0-dev`, is the
  tag of the image `task proxy:image` builds locally.
- **Container**: `--cache-dir /cache`, with `Options.CacheDir` (made `0700`) mounted there & run as its owner, on a
  read-only root. Its stderr lines are logged at debug, tagged `component=proxy`.
- **Initialize**: with the bot config's cache limits, or no cache when it is off, & the bot-wide allow & deny rules. Its
  CA certificate is kept for plugins.
- **Its imports**: `host.log` records are logged tagged `component=proxy`. `host.request` reports are logged tagged with
  the plugin whose session made them (see [Telemetry](#telemetry)). `host.idToken` calls `Options.IDToken`.
- **Failure**: a proxy that fails to start, or exits, is remembered: every later load needing it fails with a
  `*ProxyError` holding its exit code & the tail of its stderr. Running plugins' requests fail at the network.
- **Close**: `Host.Close` closes every plugin, then the proxy's peer, which stops it, then its container.

### ID tokens

The proxy asks the host for an OIDC ID token when one of a session's OIDC secrets must be minted. By default,
`GitHubActionsIDToken` asks GitHub Actions: a `GET` to `ACTIONS_ID_TOKEN_REQUEST_URL` with the audience, authorized by
`ACTIONS_ID_TOKEN_REQUEST_TOKEN` (a workflow needs `id-token: write`). Without those env vars it fails with
`ErrNoIDTokenSource`. Set `Options.IDToken` for any other source. The proxy is only ever answered with a safe message,
never a token. A failure is logged at warn, with the built-in source's error, but only the type of the error of a source
set in `Options.IDToken`, as its message might hold a token.

## A plugin's network

Loading a plugin gives it a sandbox of its own, every container & tool of the plugin running in it:

| Plugin network   | Proxy disabled | Sandbox          | Session | Secret references become |
| ---------------- | -------------- | ---------------- | ------- | ------------------------ |
| `false`          | either         | offline          | none    | (none allowed)           |
| default / object | no             | with the gateway | opened  | placeholders             |
| default / object | yes            | direct           | none    | real values              |

- **Secrets**: the session holds exactly the bot secrets the plugin's config references (`${secret:NAME}`), never the
  others, mapped field for field onto the proxy's types, a value or one of the five OIDC credentials.
- **Placeholders**: each reference, at any depth & any number of times, becomes the session's placeholder for it, & a
  `$${secret:` a literal `${secret:`. The caller's config is never changed, so a plugin can be loaded many times,
  concurrently, each with its own placeholders.
- **Direct**: with the proxy disabled, a plugin gets a direct sandbox, its real secret values, & no rules. A referenced
  OIDC secret then fails the load with an `*OIDCNeedsProxyError`, as only the proxy can mint it.
- **Session**: on the sandbox's network, with the plugin's allow & deny rules, & caching unless the plugin (or the bot
  config) turns it off. Its ID is `<plugin name>-<8 random hex>`.

### Config as env vars

A container's env starts with the plugin's config, one var per entry, each key upper-cased: a string as is, a number as
its decimal digits & a boolean as `true` or `false`, eg: `{ github_token: abc, retries: 3, draft: true }` gives
`GITHUB_TOKEN=abc`, `RETRIES=3` & `DRAFT=true`. Config guarantees snake_case keys & scalar values. The config env is
held in memory only & never logged.

For a plugin with a session, the proxy's env is appended after it, so it wins over a `with` key such as `https_proxy`:

- `HTTP_PROXY`, `HTTPS_PROXY`, `http_proxy` & `https_proxy` are `http://doup-proxy:3128`, & `NO_PROXY` & `no_proxy` are
  empty;
- the proxy's CA is written to `/etc/doup/ca.pem`, which `SSL_CERT_FILE`, `NODE_EXTRA_CA_CERTS`, `CURL_CA_BUNDLE`,
  `GIT_SSL_CAINFO` & `REQUESTS_CA_BUNDLE` point at.

Offline & direct plugins get neither.

## Plugins & containers

`Ecosystem.Start(ctx, Workspace)` starts a container on one workspace dir, mounted at `/workspace` read-only or
writable, running as the dir's owner. Discovery & lookups use a read-only container. Each update uses a fresh container,
on its own writable worktree, which also gets an empty, writable `/container-init` scratch dir. `Platform.Start(ctx)`
starts a container without any workspace, as the image's own user. `Start` returns once the container is running: there
is no handshake, so a plugin of the wrong kind, or one that rejects its config, shows on its first call.

**Scratch & cache dirs.** A plugin & its tools run as the workspace's owner, who may not be the user doup runs as. So
the host makes a private dir (`0700`) under `Options.TempDir`, & every scratch & tool cache dir inside it with mode
`0777`. Containers reach each through its own bind mount, so they never traverse the private dir, & no other user on the
machine can. A dir holding files a container made as another user may not be removable, which is logged.

**A container's end.** Its stderr lines are logged at debug, masked, & the last 4 KiB kept. When the plugin exits, its
end is settled once, after all of its output has been delivered (a last line without a newline included): every call in
flight & every later one fails with the same `*CrashedError`, holding its exit code & stderr tail. A container the host
closed fails its calls with `ErrClosed` instead.

### Notes plugins

An ecosystem's image declares the notes plugins it depends on as labels, `dev.doup.notes.<name>=<value>`
([ADR-0048](../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)), where the value
is an image pinned by digest (a short name expanding to `ghcr.io/brad-jones/doup-openspec/notes-<name>`), or a local
image ID, which is never pulled & runs without the unlocked local images opt-in, as it is a content digest too.
`Ecosystem.Notes(ctx, name)` returns the started `*NotesContainer` of `name`:

- The ecosystem image's labels (`Runtime.ImageLabels`) are read once, & each name is loaded & started once, on first
  use. Neither is tied to its caller's `ctx`, which only stops that caller waiting, so concurrent callers share one
  load. Their result, a container or an error, is kept until the ecosystem is closed: a failed pull isn't retried in the
  run.
- A name the image doesn't declare is an `*UnknownNotesPluginError`, & a value that isn't pinned (a tag or a range) an
  `*InvalidNotesPluginError`. Nothing is started for either.
- A notes plugin is named `<ecosystem>/<name>` & has the ecosystem's `with` (secrets resolved for its own session) &
  network, in a sandbox & proxy session of its own. Its container has no workspace, like a platform's.
- `Ecosystem.Close` cancels the loads in flight, waits for them, & closes every notes plugin, before the ecosystem
  itself. A crashed notes container isn't restarted.

`EcosystemContainer.ResolveSources` asks the ecosystem where the notes of some versions are, & is optional (see
`IsUnsupported`). `NotesContainer.FetchReleaseNotes(ctx, source, versions)` then reads them. `doup_core` drives both.

### Calls

Each typed method is traced, carries its span's W3C trace context in `_meta`
([ADR-0015](../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md)), & checks the plugin's
answer against the method's result schema before decoding it, as plugins' answers are untrusted:

| The plugin's answer                                    | The caller gets                                       |
| ------------------------------------------------------ | ----------------------------------------------------- |
| a result matching the schema                           | the decoded result                                    |
| a result that doesn't match, or doesn't decode         | `*InvalidResponseError` (plugin, method & problems)   |
| a declared plugin error                                | `*PluginError` of its kind, with its message & causes |
| "method not found" (`-32601`)                          | `*PluginError` of kind `Unsupported`                  |
| any other JSON-RPC error, eg: from a panicking handler | `*PluginError` of kind `Other`                        |
| none, as the connection ended                          | the container's end: `*CrashedError` or `ErrClosed`   |
| none yet, as `ctx` is done                             | `ctx.Err()`                                           |

A `*PluginError` matches `doup_plugin`'s errors with `errors.Is`, eg: `errors.Is(err, doupplugin.ErrNotFound)`.
`IsUnsupported(err)` tells a method a plugin doesn't implement, eg: the optional `inspectBranches`. Plugin messages &
causes are masked.

**Concurrency.** A container answers calls concurrently, in any order, except `ApplyUpdates`:

- it fails with `ErrReadOnlyWorkspace` on a read-only container, & with `ErrUpdateInProgress` while another update is in
  flight on the container, without calling the plugin;
- when its `ctx` is done before the plugin answers, the container is closed: its tools are killed & it is stopped &
  removed before `ApplyUpdates` returns `ctx.Err()`, so nothing of the plugin's still writes to the workspace.

Plugins' calls to the host aren't capped: the host's handlers are cheap, except `host.run`, which only runs during an
update, & so is bounded by the update flow's concurrency.

## `host.run`

An ecosystem plugin may run a tool container to completion, only while an `applyUpdates` call to the same container is
in flight. Every other call fails with `RunNotPermitted`. A writable container has an update slot: `ApplyUpdates` fills
it, & once the plugin answers it stops admitting tools, kills those it admitted, & waits for them to be gone before
returning.

- **Checks**: an empty image or command, a relative working dir, or an env var name that is empty or holds `=` fails
  with `RunInvalidRequest`, listing every problem in its data.
- **The tool**: runs in the plugin's sandbox with the plugin's network & session, as the workspace's owner, with no
  capabilities, in `/workspace` unless the request says otherwise. It gets `/workspace` (writable), the plugin's
  `/container-init` (read-only) & `/container-cache`, a dir shared by every tool of the plugin until the plugin is
  closed, which the plugin's own containers never see. Its env is the request's, sorted by name, then the proxy's env,
  which wins, with the proxy's CA.
- **Bounds**: it is killed & removed when the call or the update ends, or after `ToolTimeout` (30 minutes, its pull
  included).
- **Outcome**: success gives its stdout & stderr. A non-zero exit fails with `RunExited`: its code, stdout & the last 4
  KiB of its stderr. Anything else, eg: an image that can't be pulled, fails with `RunFailed`, whose reason names the
  image. The plugin gets its output unchanged.
- **Reporting**: each line the tool writes is cleaned of terminal control sequences (what a terminal would show last of
  it, so `\r` progress keeps its last state), masked, & logged at debug as `tool output`, with `tool started` & `tool
  finished` (exit code & `took_ms`) around it, tagged with the plugin, image, command, `dir` (the working dir it runs in
  inside its container, `/workspace` unless the request gives one), stream & the workspace's `LogAttrs`
  ([ADR-0044](../../docs/decisions/0044-stream-tool-output-to-the-hosts-logs-and-to-progress-as-an-actions-latest-line.md)).
  When the container's `Workspace.Observer` is set, it is told of the run's start (`ToolStarted`, with its image,
  command & dir, returning a `ToolObserver`), each line that isn't blank (`Output`) & its end (`Finished`, with the exit
  code, or nil & the same reason the plugin gets), never concurrently for one run, & of the plugin's `host.log` messages
  (`PluginLogged`). No span holds a line.

The handler only ever answers with the interface's errors, so no host error text reaches a plugin.

## Telemetry

Logs go through `log/slog` & spans through OpenTelemetry's global tracer provider, as `doup_host`
([ADR-0031](../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md)):

- **Spans**: `plugin.start` (plugin, image, role), `plugin.<method>` (plugin, image, `rpc.method`) & `plugin.run`
  (plugin, tool image, exit code), each recording its error, masked. `doup_sandbox`'s spans sit beneath them.
- **Plugin logs**: each `host.log` record is logged at its level, with its message & attributes, tagged `plugin=<name>`.
  A level the interfaces don't define is logged at info, with the level as an attribute. A record that carries a call's
  trace context is logged within that call's span
  ([ADR-0012](../../docs/decisions/0012-plugins-log-through-a-host-log-notification.md)).
- **Stderr**: plugins' & the proxy's stderr lines are logged at debug, tagged with the plugin or `component=proxy`.
- **Request reports**: logged as `plugin request`, tagged with the plugin, with the method, URL (placeholders only),
  status, decision, reason, cache & duration: at warn when denied or failed, otherwise at debug.
- **Masking**: each loaded plugin has a masker of every secret value the host holds for it. Everything a plugin sends is
  masked, as `<redacted>`, before it is logged, recorded on a span, returned in an error or given to an observer:
  `host.log` messages & attributes at any depth, stderr lines & tails, its tools' commands & output lines, & plugin
  error messages & causes. With the proxy on, a plugin only has placeholders, so this is defence in depth. With it off,
  it is the only protection.
- **Tools**: a tool's start, end & every output line are logged at debug, masked, as `host.run` says.
- **Never logged**: a plugin's config. No span holds a tool's output.

## Tests

- `src/` (unit, no daemon): resolving, notes labels & loading notes plugins once (through the `notesPlugins` seams), the
  sandbox & secrets table, mapping every secret kind, placeholders & config env vars, the proxy env, dir modes, the
  update slot & request checks (under `-race`), every row of the call error mapping against a fake plugin over
  `net.Pipe`, the masker, telemetry with an in-memory span exporter & a capturing slog handler, the ID token client
  against `httptest`, & driving an in-process proxy over `net.Pipe`.
- `tests/e2e/` (end to end, `task test:e2e`, never cached): one test per `host/*` scenario, against a real Docker daemon
  & the real proxy image. Without a daemon they are skipped, unless `CI` is set. `DOUP_TEST_DOCKER=false` always skips
  them, as CI does on runners that can't run Linux containers
  ([ADR-0032](../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)). `TestMain` builds
  `tests/e2e/fixture/main.go` (`CGO_ENABLED=0`, linux, the host's arch) into `doup-host-fixture-ecosystem:test`,
  `doup-host-fixture-platform:test` & `doup-host-fixture-notes:test`, `FROM scratch`, & an ecosystem image,
  `doup-host-fixture-ecosystem-notes:test`, labelled with the notes image's local ID as its notes plugin `fixture`. The
  proxy image comes from `task proxy:image`, which `task test:e2e` runs first. Tools run `busybox:stable`. An HTTP
  server on the host's addresses stands in for upstreams, allowed by IP, as the proxy denies addresses that aren't
  public otherwise. Each test checks nothing of its runtime's session is left behind. `scripts_test.go` runs TypeScript
  script plugins in `docker.io/oven/bun:1-slim`, the guide's example among them, & needs `bun` on the `PATH` to check
  the SDK bundle is fresh.

```sh
pixi run -- task proxy:image
cd projects/doup_host/tests && pixi run -- go test -race -count=1 ./e2e/...
```
