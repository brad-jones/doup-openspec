# Tasks

## 1. The host names a tool's working dir

- [x] 1.1 In `projects/doup_host/src/plugin.go`, change `ContainerObserver.ToolStarted(image, command string)` to
      `ToolStarted(image, command, dir string)`, documenting `dir` as the tool's working dir in its container. In
      `src/run.go`, work out the real working dir (`request.WorkingDir`, or `/workspace`) once in `runTool`, & give it
      to both `runSandboxed` (which runs the tool in it, unmasked) & `startReport`, which masks it only for what it
      reports: `slog.String("dir", dir)` among the attributes the report's logger is tagged with, & the observer's
      `dir`. Update the test observers in `src/run_test.go` & `tests/e2e/tools_test.go`. Verify with `src/run_test.go`:
      a tool run with `WorkingDir` `/workspace/lib` & one without give the observer `/workspace/lib` & `/workspace`; the
      `tool started`, `tool output` & `tool finished` debug records all carry the same `dir`; & the `tool finished`
      record of a tool exiting 0 carries the container's `LogAttrs` (eg: `repo` & `action`), `image`, `command`, `dir`,
      `exit_code` & `took_ms`; & a working dir holding a configured secret reaches the observer & the debug records
      masked, while the sandbox gets it unmasked (the `host/tools` "Working dir" & "Secret in working dir" &
      `host/telemetry` "Tool end names its dir" & "Default dir" scenarios, & the host's half of `cli/progress`
      "Successful tool when verbose").
- [x] 1.2 Update `projects/doup_host/README.md`'s description of the observer (`ToolStarted`) & of the tool debug logs
      to name the working dir. Verify with `pixi run -- task lint:docs`.

## 2. Core carries the dir on its tool events

- [x] 2.1 In `projects/doup_core/src/events.go`, add `Dir string` to `ToolStarted` (documented as the tool's working dir
      in its container), & in `src/action_report.go` take the observer's `dir`, mask it like the image & command & set
      it. Update every caller & check of it in `doup_core`'s tests: `src/action_report_test.go` (its `ToolStarted`
      calls, plus a test that a dir holding a secret is masked), `tests/fakes_test.go`'s `defaultTool` (pass a dir, eg:
      `/workspace`) & `tests/progress_test.go`'s whole-event check of `ToolStarted` (expect that `Dir`). Verify with
      `pixi run -- task test:unit` & `pixi run -- task test:integration` for `doup_core` (the `core/progress` "Two
      tools" scenario: each tool's start has its image, command & working dir).
- [x] 2.2 Update `projects/doup_core/README.md`'s event table row for `ToolStarted` to say it carries the working dir.
      Verify with `pixi run -- task lint:docs`.

## 3. Plain progress records a tool only when it fails

- [ ] 3.1 In `projects/doup_cli/cmd/progress_plain.go`, keep `Dir` in `plainTool` from `ToolStarted`; in `toolFinished`,
      forget the tool & write no record when `ExitCode` is 0; otherwise write the warn record with `dir` after
      `command`. Update the comment on `toolFinished`. Leave `progress_live.go` alone. Verify with
      `cmd/progress_test.go`: a tool exiting 0 writes nothing; one exiting 1 writes `tool finished` at warn with repo,
      action, image, command, `dir`, exit code & `took_ms`; one that couldn't be run writes it at warn with `dir` &
      `error` & no exit code; & in JSON the failing record names its event & `dir`. With task 1.1's host test, this
      covers `cli/progress` "Successful tool when verbose": plain progress writes nothing for the tool, & the host's
      debug `tool finished` record is the one record `-vv` shows.
- [ ] 3.2 In `projects/doup_cli/cmd/preview_scenarios.go`, give every emitted `ToolStarted` the `Dir` `/workspace`, the
      dir the failing tool's scripted error already names (`go mod tidy in /workspace: ...`), so a failure's record &
      its error name the same place. In `cmd/preview_test.go`'s `TestTheExecuteScenarioPlaysAsRecords`, replace the
      `3*14` count of `tool finished` records with exactly 1, the `WARN  tool finished` one, & replace the `command="go
      mod tidy" exit_code=1 took_ms=` assertion with `command="go mod tidy" dir=/workspace exit_code=1 took_ms=`, as
      `dir` now comes between them. Verify with the preview tests (they need the `preview` build tag, as `task
      test:unit` runs them) & by playing `pixi run -- task run:preview-progress -- execute --progress plain --speed 0`:
      only the failing tool has a `tool finished` record, at warn with its `dir` (`cli/progress-preview` "Execute
      plain").
- [ ] 3.3 Check live progress is unchanged: `cmd/progress_live_test.go`'s golden frames pass without being regenerated,
      & `pixi run -- task run:preview-progress -- execute --progress tty` still shows each tool's command & latest line
      under its action (`cli/progress` "Live progress unchanged").
- [ ] 3.4 In `projects/doup_cli/README.md`'s "Plain" progress section, say a tool gets a `WARN` `tool finished` record
      only when it didn't exit with code 0, with its image, command, `dir`, exit code (when it has one) & `took_ms`, &
      add "a tool that exits with code 0 (its end is logged at debug, with its dir)" to the list of what plain progress
      has no record for. Verify with `pixi run -- task lint:docs` & by reading the section against `cli/progress`.

## 4. The Go plugin checks a workspace's selected target once

- [ ] 4.1 In `projects/doup_plugins/ecosystem/go/cmd/tools.go`'s `maintain`, when checking a `go.work` (`f.work !=
      nil`), run the `go list -mod=readonly -m -f {{.Version}} <target>` check only for the first member (in the sorted
      order already used) that passes today's per-member gate, & fail with `InvalidWorkspace` "target not selected in
      <go.work name>" on a mismatch. Leave the standalone checks & every `go list -deps -test ./...` as they are. Verify
      with a unit test in `cmd/update_test.go` whose fake host records every `RunRequest` & answers `go env GOVERSION`
      with a version at least the one `compiler` wants (`maintain` fails otherwise), the `go list -mod=readonly -m -f
      {{.Version}} <target>` check with the target version (not every `go list -m`, which `list -m all` also matches), &
      everything else with empty output: for a fixture workspace of 3 members each requiring the target directly, the
      version check runs 3 times with `GOWORK=off` & once with `GOWORK` set to the `go.work`, & `-deps -test` runs 6
      times (the `ecosystem-go/updates` "Workspace of three members" scenario); & a fake answer of another version in
      workspace mode fails with `InvalidWorkspace` naming the `go.work` ("Workspace selects another version"); & for a
      workspace whose first member in sorted order doesn't require the target, the `GOWORK`-set version check runs once,
      with the `WorkingDir` of the first member that does.
- [ ] 4.2 Note in `projects/doup_plugins/ecosystem/go/README.md`'s "Applying an update" that each affected module is
      checked on its own (where it resolves without its workspace) & inside its workspace, & that a workspace's
      selection of the target is checked once, while each module requiring it that resolves on its own has its own
      selection checked too. Verify with `pixi run -- task lint:docs`.

## 5. Integration

- [ ] 5.1 Run `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task test:integration`, &
      `CGO_ENABLED=0 go build ./...` in `doup_host`, `doup_core`, `doup_cli` & the Go plugin, & fix what they find.
      Verify they all pass.
- [ ] 5.2 Run the end to end tests of the projects touched (`doup_host`'s tools & the Go plugin's apply tests) with
      `pixi run -- task test:e2e` where docker is available, & verify they pass; if docker isn't available, say so in
      the PR rather than skipping silently.
