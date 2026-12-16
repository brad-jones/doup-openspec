# Proposal

## Why

`doup_core` runs the whole update pipeline, local mode included, but nothing runs `doup_core`. Its own docs call the CLI
"a thin layer over it", & its `Example_updateLocal` is commented "what `doup update --local [DIR]` does". Until a `doup`
binary exists, doup can't be pointed at a real repo, so nothing built so far has been tried end to end: platform plugin,
ecosystem plugin, proxy, git & containers together.

This change adds that binary, with just enough to run `doup update --local` against this repo, as the Rust version's
[`run:update` task](https://github.com/brad-jones/doup/blob/master/Taskfile.yaml#L309-L324) did. That is doup's first
real dogfood run. The root command also gets the logging & tracing setup that
[ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md) requires, so every later command
inherits it.

## What Changes

- **A new executable-only Go module, `projects/doup_cli`.** Built with cobra & fang
  ([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)). Its binary is named `doup`, not
  `doup_cli`, which is an exception to the repo's naming rule, documented in its README.
- **`doup update`.** Updates every repo in the bot config. Flags:
  - `--dry-run`: works out every action without doing any of them.
  - `--local [DIR]`: updates only the repo checked out at or above `DIR` (the current dir by default).
  - `--allow-unlocked`: runs plugin images that exist locally but aren't in `doup.lock`, eg: plugins just built.

  While a run is in progress, it prints one progress line per event to stderr. When the run ends, it writes a report of
  every repo's actions, reasons & errors to stdout. The exit status says whether every repo succeeded. Ctrl+C cancels
  the run cleanly, & a second Ctrl+C forces the process to exit.
- **Global logging & tracing flags & env vars.**
  - Logs default to `warn`, as the progress lines already tell the run's story. `-v`, `-vv` & `-vvv` raise that to
    `info`, `debug` & `trace`. `-q` lowers it to `error` & also silences the progress lines, & `-qq` turns logging off.
  - `--log-format human|json` picks the log format.
  - `DOUP_LOG=<level>` overrides the flags.
  - Logs go to stderr, & known secret values are masked in them.
  - Traces & logs are exported only when the standard `OTEL_*` env vars ask for it, over OTLP using either HTTP or gRPC.
- **A new ADR superseding ADR-0011.** ADR-0011 wanted gRPC kept out of the binary. A spike showed that the official
  OTLP/HTTP exporters import gRPC internally anyway, so that can't hold. Since the gRPC exporters add only about 137 KB,
  the new ADR offers OTLP over gRPC too, picked with the standard `OTEL_EXPORTER_OTLP_PROTOCOL` env var. It also changes
  the default log level from `info` to `warn`, as above. Everything else in ADR-0011 carries over.
- **Dogfooding.**
  - A `doup.yaml` at this repo's root, with the `github` platform & `go` ecosystem.
  - A `build:doup_cli` task, which cross-compiles `doup` for every supported platform.
  - A `run:update` task. It builds `doup` & the proxy, platform-github & ecosystem-go images, then runs `doup update
    --local --allow-unlocked` against this repo with `gh`'s token. It opens real pull requests unless given `--
    --dry-run`.
- **Out of scope**:
  - Every other command: `init`, `add`, `remove`, `lock`, `cache` & `self-update`.
  - A live TUI, & a machine-readable event or report output (eg: `--output json`).
  - Publishing images or binaries, & CI workflows.
  - Script plugins.

## Capabilities

### New Capabilities

- `cli/update`: the `doup update` command. Covers bot & local mode, dry runs, allowing unlocked images, the progress
  lines, the final report, exit statuses & cancellation.
- `cli/logging`: how every doup command logs & traces. Covers verbosity flags & `DOUP_LOG`, log formats, which output
  goes to stderr & which to stdout, masking secret values, & telemetry export that only happens when configured.

### Modified Capabilities

None. `core/update`, `core/local-mode` & `core/progress` already define the semantics the command exposes.

## Impact

- **New module**: `projects/doup_cli` (`cmd/` only), registered in `go.work`. It has no `tests/` module. The
  `run:update` task is the end-to-end check, as it needs Docker, GitHub & a token.
- **Dependencies**:
  - cobra, fang & charmbracelet/log, all new.
  - The OpenTelemetry SDK, its OTLP trace & log exporters (HTTP & gRPC), & the otelslog bridge.
  - The doup modules `doup_core` & `doup_config`.

  Everything stays pure Go & CGO free.
- **ADRs**:
  [ADR-0031](../../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md)
  supersedes [ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md). It's already
  recorded, & the index is updated.
- **Taskfile**: `build:doup_cli` is added & registered in `build`. `run:update` is added.
- **Repo root**: a new `doup.yaml`. Once `run:update` runs, doup opens pull requests against this repo's Go modules.
