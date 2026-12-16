# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to record
      [ADR-0031](../../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md),
      superseding ADR-0011, & update `docs/decisions/README.md`. Verify `pixi run -- dprint check docs/decisions/*.md`
      passes. (Done while planning.)
- [x] 1.2 Point the ADR-0011 links in the `doup_host`, `doup_git`, `doup_registry` & `doup_core` READMEs at ADR-0031.
      Verify `grep -rl 0011-log-with projects` finds nothing.

## 2. The `doup_cli` module, root command & build

- [x] 2.1 Create `projects/doup_cli` with `go.mod` & `cmd/`, executable only per design D1. Register it with `pixi
      run -- go work use ./projects/doup_cli`. Add cobra, fang, charmbracelet/log, the OpenTelemetry SDK (trace & log),
      the OTLP trace & log exporters (HTTP & gRPC) & the otelslog bridge. Run `pixi run -- task tidy`. Verify `pixi
      run -- go work edit -json` lists the module.
- [x] 2.2 Add `cmd/main.go` (`version`, ldflags-set, default `0.0.0-dev`) & `cmd/root.go` (the root `doup` command, run
      through `fang.Execute`, exiting `1` on error), per design D1 & D7. Verify `go run ./projects/doup_cli/cmd
      --version` prints `0.0.0-dev`, & `CGO_ENABLED=0 go build ./...` succeeds in the module.
- [x] 2.3 Add the `build:doup_cli` task, cross-compiling `doup-<os>-<arch>` (`.exe` on Windows) for all six platforms
      into `projects/doup_cli/bin/`, with `-trimpath` & `-X main.version={{.VERSION}}`, `sources:` & `generates:`, &
      register it in the top-level `build` task, per design D2. Verify `pixi run -- task build:doup_cli` writes six
      binaries & a second run is skipped as up to date.
- [x] 2.4 Write `projects/doup_cli/README.md`: what doup is, the binary name exception (design D2), building, & the
      global flags (filled in by later groups). Verify it renders with `pixi run -- dprint check`.

## 3. Logging & redaction

- [x] 3.1 Implement level selection per design D8: `-v`/`-q` counts (warn default, info, debug, trace, error, off), both
      at once as a usage error unless `DOUP_LOG` is set, `DOUP_LOG` overriding them case-insensitively, & invalid values
      as a usage error listing the levels. Verify unit tests for each `cli/logging` scenario under "Verbosity flags pick
      the log level" & "DOUP_LOG overrides the flags".
- [x] 3.2 Implement the handler chain per design D8: the locked stderr writer, charmbracelet/log's handler (with a
      `TRAC` level, styled only on a terminal) or `slog.JSONHandler` (with `TRACE`), & `--log-format` validation. Verify
      unit tests for "Logs go to standard error", "JSON logs in CI" & "Not a terminal", & that a trace record renders
      with its level name in both formats.
- [x] 3.3 Implement the redacting handler per design D9: a concurrency-safe secret set masking `<redacted>` in the
      message, nested groups, `LogValuer`s, errors, stringers & any other value holding a secret, wrapping every other
      handler. Verify unit tests for "Token in an error", nested groups, other values, & a secret added after the
      handler was built, under `-race`.
- [x] 3.4 Document verbosity, `DOUP_LOG`, `--log-format` & masking in the README. Verify the documented levels match the
      unit test table.

## 4. Telemetry

- [x] 4.1 Implement detection & protocol selection as pure functions over the environment, per design D10: per-signal
      endpoints & exporters, `OTEL_SDK_DISABLED`, `none`, other exporter values as a usage error, the protocol variables
      (`http/protobuf` default, `grpc`), & unsupported protocols as a usage error. Verify unit tests for "Nothing set",
      "Endpoint set", "Unsupported exporter", "gRPC collector" & "Unsupported protocol", & that nothing configured
      creates no provider.
- [x] 4.2 Implement the providers (batch processors, `service.name`/`service.version`), the globals & W3C propagator,
      the otelslog bridge in the multi handler, the root span named after the command path, the teardown run by `main`
      with a 5 second shutdown timeout, & `otel.SetErrorHandler` logging at `warn` through the console handler only, per
      design D10. Verify a unit test exporting to an in-process OTLP/HTTP server receives the root span, a span started
      from the run's context beneath it, & a bridged log record carrying that span's context ("Update trace"), & a test
      against a refused endpoint returns within the timeout without an error ("Collector down").
- [x] 4.3 Document telemetry export (variables, protocols, flushing) in the README. Verify the variables listed match
      those read in 4.1.

## 5. `doup update`

- [x] 5.1 Implement the `update` command's flags & args per design D3: `--dry-run`, `--local`, `--allow-unlocked`, at
      most one `DIR`, & `DIR` without `--local` as a usage error. Verify unit tests for "Current directory", "Given
      directory" & "Unexpected argument", with `runUpdate`/`runLocal` swapped for fakes.
- [x] 5.2 Implement loading & running per design D4: `LoadBotOrDefault` for both modes, bot mode failing without repos,
      `UpdateLocal` for local mode, every secret & credential added to the redactor once loaded, & `Options` built from
      the flags, `version` & the logger. Verify unit tests that the fakes get the expected `Options` & dir, "No bot
      config" fails saying the bot config has no repos before any run, & a local pre-check error is returned without a
      report ("Not a repo").
- [x] 5.3 Implement signal handling & exit statuses per design D7: the first `SIGINT`/`SIGTERM` cancels the context &
      stops listening, & an unsuccessful report returns `M repo(s) weren't successful` after the report is written.
      Verify unit tests for "All successful" & "A dependency lookup failed" exit statuses, & that a fake run sees its
      context cancelled when the process signals itself once.
- [x] 5.4 Document `doup update` in the README: usage, flags, local mode, unlocked images & exit statuses. Verify `doup
      update --help`'s flags match the README.

## 6. Progress & the report

- [x] 6.1 Implement the progress observer per design D5: one line per event (no line for `BranchInspecting`), naming the
      repo by its redacted origin, styled only on a terminal without `NO_COLOR`, through the locked stderr writer, &
      installed only at `warn` or more verbose. Verify unit tests rendering every event type, for "Update found &
      opened", "Quiet", "DOUP_LOG silences progress" & "Branch inspection".
- [x] 6.2 Implement the report renderer per design D6, porting the Rust `render`: per repo origin, dependency errors,
      padded outcomes with reason & URL or error, repo error, "nothing to do", & the closing count, with multi-line
      errors indented. Verify unit tests comparing expected text for "Mixed outcomes", "Nothing to do", "Push rejected"
      & every outcome kind, & that "Token in origin" leaves no secret in the output.
- [x] 6.3 Show the progress & report formats in the README. Verify the examples match the renderers' test output.

## 7. Dogfooding this repo

- [x] 7.1 Add `doup.yaml` at the repo root & the `run:update` task, as in design D11. Verify `pixi run -- task
      run:update -- --dry-run` builds `doup` & the three images, then reports planned actions for this repo's Go modules
      & exits `0`, with no branch or pull request changed on GitHub.
- [x] 7.2 Run `pixi run -- task run:update` for real. Verify the pull requests it reports as done exist on
      `brad-jones/doup-openspec`, are committed as `doup[bot]`, & that a second run reports them as skipped (up to
      date).
- [x] 7.3 Mention `task run:update` in `projects/doup_cli/README.md` & the root `README.md`, including its prerequisites
      (Docker, & `GITHUB_TOKEN` or `gh`) & `-- --dry-run`. Verify the documented command runs as written.

## 8. Integration checks

- [x] 8.1 Verify `pixi run -- task lint` passes (including every module tidy on its own) & `pixi run -- task test`
      passes.
- [x] 8.2 Verify `CGO_ENABLED=0 go build ./...` succeeds in `projects/doup_cli`, & that every `cli/update` &
      `cli/logging` scenario is covered by a unit test or by 7.1–7.2.

## Workflow follow-up

- Archive the change once implemented & verified, checking the ADR index is current.
