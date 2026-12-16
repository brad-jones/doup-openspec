# Design

## Context

See proposal.md for why. The pipeline, local mode, reports & progress events all exist in
[`doup_core`](../../../projects/doup_core/). Its design (`add-doup-core`, D2) set itself the goal of "nothing left for
the CLI to decide beyond flags, rendering & exit codes". What this change uses:

| Module                                          | What the CLI uses                                                                                                                                  |
| ----------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`doup_core`](../../../projects/doup_core/)     | `Update`, `UpdateLocal`, `Options` (`Bot`, `Version`, `DryRun`, `AllowUnlocked`, `Observer`, `Logger`), the events, `UpdateReport` & its `Success` |
| [`doup_config`](../../../projects/doup_config/) | `LoadBotOrDefault`, & the merged bot config's secrets & auth, for redaction                                                                        |
| [`doup_git`](../../../projects/doup_git/)       | `RedactURL`, already applied to every `RepoID.Origin` by core                                                                                      |

Constraints from the ADRs:

- The CLI is cobra & fang ([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)).
- Logging & tracing follow
  [ADR-0031](../../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md), which
  supersedes ADR-0011 as part of this change.
- Progress is rendered from typed events, never from log text
  ([ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md)).
- Plugins run only what was locked, except through the explicit unlocked opt-in
  ([ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)).

The Rust version's
[`update` command](https://github.com/brad-jones/doup/blob/master/projects/cli/src/commands/update.rs) is the model for
flags & the report.

## Goals / Non-Goals

**Goals:**

- A root command whose logging & telemetry setup every later command (`lock`, `init`, …) inherits unchanged.
- Everything except the run itself unit-testable: flag parsing, levels, protocol selection, redaction, progress lines,
  the report & exit statuses.
- `task run:update` runs doup against this repo from a clean checkout, with nothing but Docker, a GitHub token & pixi.

**Non-Goals:**

- Any rendering logic in `doup_core`. It stays data only.
- A `tests/` module. `run:update` is the end-to-end check, as it needs Docker, GitHub & a token. `doup_core`'s own
  integration tests already cover the pipeline.
- Publishing images, binaries or a lock for this repo.

## Decisions

### D1. Module layout: executable only

`projects/doup_cli` holds only `cmd/` (package `main`), with no `lib.go` & no `src/`. `doup_core` is already the
library, so the CLI has nothing worth importing. The module is registered in `go.work`.

| File               | Holds                                                                                  |
| ------------------ | -------------------------------------------------------------------------------------- |
| `cmd/main.go`      | `version` (set by ldflags), signal handling (D7), `fang.Execute`, the exit status.     |
| `cmd/root.go`      | The root command, its global flags, & the setup & teardown of logging & telemetry.     |
| `cmd/logging.go`   | Picking the level (D8), the handler chain, the trace level & the locked stderr writer. |
| `cmd/redact.go`    | The redacting slog handler & its secret set (D9).                                      |
| `cmd/telemetry.go` | Detecting configuration, picking exporters (D10), providers, the root span & flushing. |
| `cmd/update.go`    | `doup update`: flags & args (D3), loading the config (D4), running, the exit status.   |
| `cmd/progress.go`  | The observer that turns each event into a line (D5).                                   |
| `cmd/report.go`    | Rendering an `UpdateReport` (D6).                                                      |
| `cmd/*_test.go`    | Unit tests next to each file (D12).                                                    |

Alternative: library plus executable (`lib.go` + `src/` + `cmd/`). Rejected. Nothing else imports a CLI, & the
go-modules rule says to promote code into `src/` only once something needs it.

### D2. The binary is named `doup`

The go-modules rule names an executable after its project, which would be `doup_cli`. The command users type is `doup`,
so `build:doup_cli` writes `projects/doup_cli/bin/doup-<os>-<arch>` (`.exe` on Windows) for all six platforms, with
`CGO_ENABLED=0` & `-trimpath`. It sets `-ldflags "-X main.version={{.VERSION}}"`, where `VERSION` defaults to
`0.0.0-dev` like the other build tasks, & is registered in the top-level `build` task. The README documents the
exception.

Alternatives: rename the project to `projects/doup` (diverges from ADR-0003's path), or amend the rule (a repo-wide
change for one project). The user chose the documented exception.

### D3. `--local` is a boolean flag with an optional `DIR` argument

pflag's optional-value flags (`NoOptDefVal`) only take a value as `--local=DIR`. In `--local ../app`, `../app` would
become a positional argument. So `--local` is a plain boolean flag, & `update` takes at most one positional argument,
`DIR`. `DIR` is only valid with `--local`, so `doup update foo` is a usage error. Help shows `doup update [--local
[DIR]]`.

### D4. Loading the bot config & running

Both modes load the bot config with `doupconfig.LoadBotOrDefault()`, which allows no `doupbot.*` file at all while still
applying `DOUP_BOT_*` env vars.

- **Bot mode**: when the loaded config has no repos, the command fails with `the bot config has no repos: …`, saying
  where to add them, before anything runs. A `doupbot.*` file with `repos: []` still fails its schema at `/repos`.
- **Local mode**: then `doupcore.UpdateLocal(ctx, dir, opts)`. Its error (not a repo, no origin, broken config) is
  returned before any report exists.

Alternative: `doupconfig.Load[DoupBotConfigFile]()` for bot mode. Rejected, because without a file it fails with a
schema error (`missing property 'repos'`) rather than saying the bot config has no repos.

Both modes pass `doupcore.Options{Bot: loaded.Merged, Version: version, DryRun, AllowUnlocked, Observer, Logger}`.
`Runtime`, `CacheDir`, `TempDir` & `IDToken` are left at their defaults. As soon as the config is loaded, its secrets
are added to the redactor (D9), before anything else is logged.

The `RunE` calls `doupcore` through two package variables, `runUpdate` & `runLocal`, which default to `doupcore.Update`
& `doupcore.UpdateLocal`. Tests swap them to check how flags map to `Options`, without Docker.

### D5. Progress: one plain line per event

The observer formats each event as one line & writes it straight to stderr. Core never calls the observer concurrently,
& writing a line is cheap, so it needs no queue. Lines name the repo by its `RepoID.Origin`, which core has already
redacted:

```
doup 0.0.0-dev: updating 1 repo (local, dry run)
github.com/brad-jones/doup-openspec: clone
github.com/brad-jones/doup-openspec: update available: go golang.org/x/sync 0.7.0 -> next 0.8.0, latest 0.8.0
github.com/brad-jones/doup-openspec: inspected doup/go/golang.org-x-sync-0.8.0 (3/5)
github.com/brad-jones/doup-openspec: planned: create pull request for golang.org/x/sync 0.8.0
github.com/brad-jones/doup-openspec: done: create pull request for … https://github.com/…/pull/12
github.com/brad-jones/doup-openspec: finished, 1 done, 1 skipped
```

- `BranchInspecting` gets no line. The matching `BranchInspected` line carries the count, which halves the noise.
- Action text comes from `Action.Describe()`, & failures show `err.Error()`, which already holds the whole chain.
- The observer is only installed when the level is `warn` or more verbose (D8). Otherwise `Observer` is nil.
- Lines are styled with lipgloss, which fang already pulls in, only when stderr is a terminal & `NO_COLOR` is unset.
- **One writer for stderr.** Progress lines & log records both go through a single mutex-guarded writer, so a log record
  from a concurrent goroutine never splits a progress line.

Alternative: a live TUI. Rejected for now. The user chose plain lines, & ADR-0031 keeps progress bars out of scope.

### D6. The report

This is a port of the Rust `render` with `Detail::Full`, written to stdout after `Update` or `UpdateLocal` returns,
whether or not the run succeeded.

For each repo, the report shows:

- its origin;
- its dependency errors;
- each action as a padded status (`planned`, `skipped`, `done`, `failed`, `not attempted`), its description & its
  reason, followed by the URL or error;
- the repo's error;
- `nothing to do` when there are no actions & no errors.

It ends with `N repo(s), M not successful`. Go errors already join their causes with `: `. Multi-line errors (eg: from
`errors.Join`) are indented under their line. Colours follow the same rule as D5, checked against stdout instead.

### D7. Exit statuses & signals

- **Exit statuses.** When `!report.Success()`, `RunE` returns an error, `M repo(s) weren't successful`, once the report
  is written. fang prints it to stderr & `main` exits `1`. Usage, config & local pre-check errors also exit `1`. A
  separate usage status (eg: `2`) was considered & left out, as nothing yet needs to tell them apart.
- **Signals.** `main` creates a context cancelled by the first `SIGINT` or `SIGTERM`, then stops listening, so a second
  signal gets Go's default behaviour & kills the process at once. Core's cancellation already waits for cleanup & still
  returns the report (`core/update`). The command then writes the report & exits `1`. Alternative: fang's
  `WithNotifySignal`. Rejected, because it doesn't make the second signal exit straight away.

### D8. Levels & formats

These follow ADR-0031.

- **Levels.** A count flag each for `-v` & `-q` (`cobra`'s `CountVarP`), mapped to `warn` (default), `info`, `debug`,
  `trace` (`slog.Level(-8)`), `error` & `off` (a level above every record). Giving both is a usage error, unless
  `DOUP_LOG` is set.
- **`DOUP_LOG`.** Read case-insensitively, & before the flags. When set, it overrides them, whatever they are. An
  invalid value is a usage error raised in `PersistentPreRunE`, before anything runs. It is never read as part of the
  `DOUP_BOT_`/`DOUP_REPO_` layers, as it has neither prefix.
- **Human format.** charmbracelet/log's slog handler, writing to the locked stderr writer, with a `TRAC` style for the
  trace level. It is styled only when stderr is a terminal.
- **JSON format.** `slog.NewJSONHandler`, with a `ReplaceAttr` that names the trace level `TRACE`.
- **Handler chain.** `redact(multi(console, otelslog?))`. Redaction wraps everything, so neither the console nor the
  exporter sees a secret.

### D9. Redaction

The redacting handler holds a set of secret strings that can be added to safely from any goroutine, & masks each one as
`<redacted>`, the same mask `doup_host` uses. Before passing a record on, it masks:

- the message;
- every string attribute, at any depth of groups, after resolving `slog.LogValuer`s;
- every `error` & `fmt.Stringer` attribute, after turning it into its string;
- any other attribute (eg: a slice, map or struct), as its `%+v` text, but only when that text holds a secret, so values
  without one keep their shape (eg: as JSON).

After the bot config is loaded, update adds every secret it knows of:

- each `secrets.*.value`;
- the HTTPS `pass` & inline SSH `key` of the shared `auth` & of each repo's `auth`.

Empty values are never added. `doup_config`'s `SecretValue` already logs as redacted, so the redactor catches what slips
past that, eg: a value inside an error message. Tokens minted through OIDC exist only in the proxy, & plugins' own
secrets are already masked by `doup_host` (`host/telemetry`) before they reach the logger.

### D10. Telemetry

Following ADR-0031:

- **When it's on.** A signal (traces or logs) is on when an OTLP endpoint is set, generic or for that signal, or when
  its `OTEL_<SIGNAL>_EXPORTER` is `otlp`. `OTEL_SDK_DISABLED=true`, or the signal's exporter set to `none`, turns it
  off. Any other exporter value is a usage error naming `otlp` & `none`. When both signals are off, no SDK provider is
  created at all. The global no-op tracer stays, so `doup_core`'s & `doup_host`'s spans cost nothing.
- **Protocol.** The signal's protocol variable, else `OTEL_EXPORTER_OTLP_PROTOCOL`, else `http/protobuf`.
  `http/protobuf` uses `otlptracehttp`/`otlploghttp`, & `grpc` uses `otlptracegrpc`/`otlploggrpc`. Anything else is a
  usage error. The exporters read the rest of the standard variables (headers, timeouts, TLS) themselves.
- **Providers.** A `TracerProvider` with a batch span processor & a `LoggerProvider` with a batch processor, both with a
  resource of `service.name=doup` & `service.version`. They are set as globals, along with the W3C trace-context
  propagator that `doup_host` uses for `_meta`
  ([ADR-0015](../../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md)).
- **Root span.** `PersistentPreRunE` starts a span named after the command's path (eg: `doup update`) & puts its context
  on the command. A teardown function returned by the setup ends the span, recording the command's error, & shuts down
  both providers with a 5 second timeout. `main` runs it after `fang.Execute` returns, as `PersistentPostRun` doesn't
  run when a command fails.
- **Export errors.** `otel.SetErrorHandler` logs export errors at `warn`, through the console handler only, never
  through otelslog, so a failing exporter can't feed itself. They never change the exit status.

### D11. Dogfooding this repo

`UpdateLocal` needs a real repo config in the checkout (`ErrNoRepoConfig` otherwise), so a `doup.yaml` is committed at
the root:

```yaml
with:
  github_token: ${secret:github_token}
platform:
  use: github
  with:
    github_repository: brad-jones/doup-openspec
ecosystems:
  - use: go
```

The file names the official plugins as they will be once they're published. The `run:update` task points them at the
local `0.0.0-dev` images through env overrides only, so the committed file stays the one a real bot run would use.

```yaml
run:update:
  desc: Runs a freshly built doup, plugins & proxy against this repo in local mode.
  deps: [build:doup_cli, build:doup_proxy:image, build:doup_platform_github:image, build:doup_ecosystem_go:image]
  env:
    GITHUB_TOKEN: { sh: 'echo "${GITHUB_TOKEN:-$(gh auth token -u brad-jones)}"' }
    DOUP_BOT_REPOS__0__ORIGIN: https://github.com/brad-jones/doup-openspec.git
    DOUP_BOT_REPOS__0__AUTH__USER: x-access-token
    DOUP_BOT_REPOS__0__AUTH__PASS: "${env:GITHUB_TOKEN}"
    DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE: "${env:GITHUB_TOKEN}"
    DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__0: api.github.com
    DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__1: github.com
    DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__2: "*.githubusercontent.com"
    DOUP_REPO_PLATFORM__USE: github:0.0.0-dev
    DOUP_REPO_ECOSYSTEMS__0__USE: go:0.0.0-dev
  cmds:
    - projects/doup_cli/bin/doup-{{OS}}-{{ARCH}}{{exeExt}} update --local --allow-unlocked {{.CLI_ARGS}}
```

- **Auth.** The checkout's `origin` is SSH. Local mode matches it to `repos[0]` by host & path, so it clones & pushes
  over HTTPS with the token, & applies `DOUP_REPO_0_*` overrides, of which there are none.
- **Secrets.** The `${env:...}` values are doup's own interpolation, resolved when the bot config loads. The proxy swaps
  the token's placeholder in only on the secret's hosts.
- **Versions.** The proxy image comes from `Version` (D4). The binary & every image default to `0.0.0-dev`, so they line
  up without passing anything.
- **Real or dry.** The task opens real pull requests by default, as the Rust task did. Use `task run:update --
  --dry-run` to only plan.

### D12. Testing

Unit tests live in `cmd/`, in package `main`, with no Docker, network or git:

- **Levels.** Flag counts, conflicting flags (with & without `DOUP_LOG`), `DOUP_LOG` (override, case & invalid values).
- **Telemetry.** Detection & protocol selection as pure functions over an env map, including that no provider is created
  when nothing is configured & that other exporter values fail. One test exports to an in-process OTLP/HTTP & gRPC
  server, to check the root span, a span started beneath it from the run's context, & a bridged log record carrying that
  span's context arrive.
- **Redaction.** Message, nested groups, error attributes, other values holding a secret & secrets added after the
  handler was built.
- **Progress.** Each event type rendered to a line, `-q` installing no observer, & no escape codes when not a terminal.
  The environment is passed in, never read from the process, so colour detection is tested in isolation.
- **Report.** A built `UpdateReport` covering every outcome, a repo error, dependency errors & "nothing to do", compared
  with expected text.
- **Update.** The root command executed with args & `runUpdate`/`runLocal` swapped for fakes. This checks the mapping to
  `Options`, `--local` & `DIR` handling, bot mode without repos, usage errors & the exit status for successful &
  unsuccessful reports.

The end-to-end check is `task run:update -- --dry-run`, then a real run, against this repo (tasks.md).

## Risks / Trade-offs

- **[A second Ctrl+C leaves containers & clones behind]** → The user chose it explicitly, & a first Ctrl+C always cleans
  up. Leftover containers are visible with `docker ps`.
- **[Secrets the bot config doesn't know aren't masked by the CLI]** (eg: a repo config's `${env:TOKEN}` that isn't a
  bot secret) → `doup_host` masks every secret it hands a plugin. The CLI's redactor is defence in depth for the bot
  config's values, per ADR-0031. Repo configs should use `${secret:...}` for credentials.
- **[`run:update` opens pull requests on this repo with the developer's own token]** → They're authored as that user &
  committed as `doup[bot]`. `-- --dry-run` plans without touching anything. The Migration Plan covers cleanup.
- **[`warn` by default hides what a run does on `info`]** → Progress lines show every moment. `-v` shows the logs.
- **[gRPC in the binary]** → Accepted in ADR-0031. It's about 18 MB with every exporter, & CGO stays off.
- **[charmbracelet/log has no trace level]** → A custom level & style, covered by a unit test. JSON uses `ReplaceAttr`.

## Migration Plan

Nothing is deployed. To roll back:

- remove `projects/doup_cli`, its `go.work` entry, the `build:doup_cli` & `run:update` tasks & `doup.yaml`;
- restore ADR-0011's status & remove ADR-0031 & its index row;
- close any pull requests & delete any `doup/` branches that `run:update` opened on this repo.
