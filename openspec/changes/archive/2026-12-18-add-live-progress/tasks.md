# Tasks

## 1. Decisions

- [x] 1.1 Record ADR-0043, "Draw progress live in a terminal & as log records elsewhere", as
      `docs/decisions/0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md` with the `adr` skill,
      amending ADR-0031, update `docs/decisions/README.md` & link it from ADR-0031 & the design's Context. Verify the
      index lists it, ADR-0031 links to it & the design's link resolves.

## 2. `doup_core`: don't log shown moments at info

- [x] 2.1 Lower `update available` & `planned` in `projects/doup_core/src/repo.go` & `done` in
      `projects/doup_core/src/execute.go` to `DebugContext` per design D7. Verify with a unit test that records a run's
      logs at info & finds none of the three, & `pixi run -- task test:unit` passes.

## 3. `doup_cli`: choose the mode & timestamp human logs

- [x] 3.1 Add the persistent `--progress auto|tty|plain` flag & resolve `a.liveProgress` in `a.setup` per design D1
      (terminal on stderr, `TERM` not `dumb`, human logs), failing with a usage error naming the three values otherwise.
      Verify unit tests for each `auto` input, `tty`, `plain`, JSON logs in a terminal & `--progress fancy` (fails
      before running anything).
- [x] 3.2 Make the human console handler report timestamps in the D1 format when progress isn't live. Verify unit tests
      that a redirected stderr's records start with an RFC 3339 millisecond time & hold no escape codes, & a live
      terminal's records have none.

## 4. `doup_cli`: the region & the shared stderr writer

- [x] 4.1 Replace `lockedWriter` with `stderrWriter` & add the `region` per design D3 (`println`, `draw`, `close`,
      truncation to width minus one, height cap, size from stderr's fd with an 80×24 fallback, cursor left visible).
      Verify unit tests over a buffer with a fake size: a log write while a frame is drawn erases it, writes the record
      whole & redraws; a frame wider than the terminal (including wide runes) is cut; `close` leaves no frame;
      concurrent writes never interleave (`-race`).
- [x] 4.2 Enable virtual terminal processing on Windows when the mode is picked, behind a `//go:build windows` file,
      with `auto` falling back to plain when it fails. Verify `CGO_ENABLED=0` cross builds for every platform in `task
      build:doup_cli` pass.

## 5. `doup_cli`: plain progress as records

- [x] 5.1 Introduce `progressRenderer` & `a.newProgress(ctx, local)` per design D2, & install it in `update.go`,
      `init_token.go` & `preview.go`, calling `close` before the report. Verify `update_test.go` & `init_test.go` pass &
      that `-q` installs no renderer.
- [x] 5.2 Implement `plainProgress` per design D6, writing the table's records through the console handler with
      redaction but no level filter & no telemetry, adding `event` for JSON. Remove `progress.line`. Verify unit tests
      for every event in human & JSON (levels, attributes, `took_ms`, `bytes`, whole error chains), "Plain progress
      skips the noise" (no records for branch starts, task updates, parts or lookups), a token in an origin & a secret
      in an error masked, & no record exported to a configured telemetry handler.
- [x] 5.3 Update the progress section of `projects/doup_cli/README.md` for the two modes, `--progress` & the timestamps.
      Verify its examples match `doup update --help`.

## 6. `doup_cli`: live progress

- [x] 6.1 Implement `progressState` & the permanent lines of `liveProgress.observe` per design D4. Verify unit tests
      that a run's events give exactly the spec's permanent lines (none for stages, lookups or parts; planned actions
      only in a dry run) with the prompter's symbols & masked origins.
- [x] 6.2 Implement `viewRows` & `viewSummary` as pure functions of the state, time & size, chosen by the run's repo
      count (5 rows, 6 summary). Verify golden tests with a fixed clock & no colour for: a pull with known & unknown
      part sizes, more parts than shown, a lookup, branches, an action, more repos than the height, a narrow terminal, &
      a summary line of 8 repos.
- [x] 6.3 Draw on an 80ms ticker started on attach & stopped by `close`, & show stopping once the context is done per
      design D5. Verify a test with a cancelled context shows `stopping` in both views, `close` waits for the goroutine,
      & `go test -race` over the preview scenarios at instant speed passes.

## 7. `preview-progress`

- [x] 7.1 Add `interruptAt` & the `interrupted` scenario per design D8, & make the preview use `a.newProgress`. Verify
      the scenario validity test covers it, `--list` shows it, & `--progress plain` & `-q` change the preview as they do
      `doup update`.
- [x] 7.2 Document the modes & the new scenario in the README's "Previewing the progress" section & the
      `run:preview-progress` task's description. Verify `pixi run -- task run:preview-progress -- --list` matches.

## 8. Integration

- [x] 8.1 Run `pixi run -- task lint` & `pixi run -- task test` & `CGO_ENABLED=0` builds of `doup_cli`. Verify they
      pass.
- [x] 8.2 Play every scenario with `task run:preview-progress` in a Linux terminal, live & with `--progress plain`, &
      piped to a file, & a real `doup update --local --dry-run -v` on this repo. Verify the region never leaves copies,
      logs appear whole above it, Ctrl+C shows stopping then the report, & the file holds timestamped records & no
      escape codes. Repeat a live preview on Windows Terminal & macOS.

## Workflow follow-up

- Archive the change once implemented & verified, syncing its specs.
