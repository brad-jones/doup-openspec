# Tasks

## 1. The host names a tool's working dir

- [ ] 1.1 In `projects/doup_host/src/plugin.go`, change `ContainerObserver.ToolStarted(image, command string)` to
      `ToolStarted(image, command, dir string)`, documenting `dir` as the tool's working dir in its container. In
      `src/run.go`'s `startReport`, work out the dir (`request.WorkingDir`, or `/workspace`) once, masked, add
      `slog.String("dir", dir)` to the attributes the report's logger is tagged with, & pass it to the observer; use the
      same value in `runSandboxed` so the two can't disagree. Update the test observers in `src/run_test.go` &
      `tests/e2e/tools_test.go`. Verify with `src/run_test.go`: a tool run with `WorkingDir` `/workspace/lib` & one
      without give the observer `/workspace/lib` & `/workspace`, & the `tool started`, `tool output` & `tool finished`
      debug records all carry the same `dir` (the `host/tools` "Working dir" & `host/telemetry` "Tool end names its dir"
      & "Default dir" scenarios).
- [ ] 1.2 Update `projects/doup_host/README.md`'s description of the observer (`ToolStarted`) & of the tool debug logs
      to name the working dir. Verify with `pixi run -- task lint:docs`.

## 2. Core carries the dir on its tool events

- [ ] 2.1 In `projects/doup_core/src/events.go`, add `Dir string` to `ToolStarted` (documented as the tool's working dir
      in its container), & in `src/action_report.go` take the observer's `dir`, mask it like the image & command & set
      it. Update `doup_core`'s tests of the action events to expect it. Verify with `pixi run -- task test:unit` for
      `doup_core`, including a test that a dir holding a secret is masked.
- [ ] 2.2 Update `projects/doup_core/README.md`'s event table row for `ToolStarted` to say it carries the working dir.
      Verify with `pixi run -- task lint:docs`.

## 3. Plain progress records a tool only when it fails

- [ ] 3.1 In `projects/doup_cli/cmd/progress_plain.go`, keep `Dir` in `plainTool` from `ToolStarted`; in `toolFinished`,
      forget the tool & write no record when `ExitCode` is 0; otherwise write the warn record with `dir` after
      `command`. Update the comment on `toolFinished`. Leave `progress_live.go` alone. Verify with
      `cmd/progress_test.go`: a tool exiting 0 writes nothing; one exiting 1 writes `tool finished` at warn with repo,
      action, image, command, `dir`, exit code & `took_ms`; one that couldn't be run writes it at warn with `dir` &
      `error` & no exit code; & in JSON the failing record names its event & `dir`.
- [ ] 3.2 In `projects/doup_cli/cmd/preview_scenarios.go`, give every emitted `ToolStarted` a `Dir` (eg:
      `/workspace/projects/<module>`). Verify with the preview tests & by playing `pixi run -- go run
      ./projects/doup_cli/cmd preview-progress execute --progress plain` (or the repo's preview task): only the failing
      tool has a `tool finished` record, at warn with its `dir` (`cli/progress-preview` "Execute plain").
- [ ] 3.3 Check live progress is unchanged: `cmd/progress_live_test.go`'s golden frames pass without being regenerated,
      & `preview-progress execute` in a terminal (`--progress tty`) still shows each tool's command & latest line under
      its action (`cli/progress` "Live progress unchanged").

## 4. The Go plugin checks a workspace's selected target once

- [ ] 4.1 In `projects/doup_plugins/ecosystem/go/cmd/tools.go`'s `maintain`, when checking a `go.work` (`f.work !=
      nil`), run the `go list -mod=readonly -m -f {{.Version}} <target>` check only for the first member (in the sorted
      order already used) that passes today's per-member gate, & fail with `InvalidWorkspace` "target not selected in
      <go.work name>" on a mismatch. Leave the standalone checks & every `go list -deps -test ./...` as they are. Verify
      with a unit test in `cmd/update_test.go` whose fake host records every `RunRequest` & answers `go list -m` with
      the target: for a fixture workspace of 3 members each requiring the target directly, the version check runs 3
      times with `GOWORK=off` & once with `GOWORK` set to the `go.work`, & `-deps -test` runs 6 times (the
      `ecosystem-go/updates` "Workspace of three members" scenario); & a fake answer of another version in workspace
      mode fails with `InvalidWorkspace` naming the `go.work` ("Workspace selects another version").
- [ ] 4.2 Note in `projects/doup_plugins/ecosystem/go/README.md`'s "Applying an update" that each affected module is
      checked on its own & inside its workspace, & that a workspace's selection of the target is checked once. Verify
      with `pixi run -- task lint:docs`.

## 5. Integration

- [ ] 5.1 Run `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task test:integration`, &
      `CGO_ENABLED=0 go build ./...` in `doup_host`, `doup_core`, `doup_cli` & the Go plugin, & fix what they find.
      Verify they all pass.
- [ ] 5.2 Run the end to end tests of the projects touched (`doup_host`'s tools & the Go plugin's apply tests) with
      `pixi run -- task test:e2e` where docker is available, & verify they pass; if docker isn't available, say so in
      the PR rather than skipping silently.
