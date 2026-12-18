# Tasks

## 1. Decisions

- [x] 1.1 Record ADR-0044, "Stream tool output to the host's logs & to progress as an action's latest line", as
      `docs/decisions/0044-stream-tool-output-to-the-hosts-logs-and-to-progress-as-an-actions-latest-line.md` with the
      `adr` skill (`proposed`), add it to `docs/decisions/README.md` & link it from the design's Context. Verify the
      index lists it & the design's link resolves.
- [x] 1.2 Once the user confirms reporting tools as action events & taking the apply slot before the worktree, set
      ADR-0044 to `accepted` with the `adr` skill. Verify its status & the index row both say `accepted`.

## 2. `doup_host`: report & log tool output

- [x] 2.1 Add `cleanLine` in `projects/doup_host/src` per design D2, with `charmbracelet/x/ansi` added via `go get` &
      `pixi run -- task tidy`. Verify unit tests over the spike's raw lines: `\r` progress keeps its last segment,
      colour codes & control runes go, tabs become spaces, a line of only blanks & codes is blank.
- [x] 2.2 Add `Observer` & `LogAttrs` to `Workspace`, & the `ContainerObserver` & `ToolObserver` interfaces, re-exported
      from `lib.go`, per design D1. Verify `pixi run -- go build ./...` in `projects/doup_host` & the README documents
      them.
- [x] 2.3 In `runTool`, set `Spec.Output` to clean, mask, log `tool output` at debug (only when enabled) & report each
      line; log `tool started` & `tool finished` at debug; call `ToolStarted` & `Finished` with the exit code or the
      reason. Verify `run_test.go` unit tests with the fake sandbox: lines reach the observer & the debug log masked &
      tagged with `LogAttrs`, blank lines reach neither, the plugin's `RunOutput` is unchanged & unmasked, a pull
      failure & a killed tool finish with no exit code & their reason, & no span attribute holds a line.
- [x] 2.4 Pass each `host.log` message, masked, to the container's `PluginLogged`. Verify a unit test that a plugin's
      message reaches the observer & is still logged as before.
- [x] 2.5 Add integration tests in `projects/doup_host/tests` per the `host/tools` & `host/telemetry` deltas: a tool
      writing a line, sleeping 2 s & writing another reports the first well before the second; a direct plugin's secret
      printed by a tool reaches the observer & logs masked & the plugin unchanged. Verify `pixi run -- task
      test:integration` passes against the Docker daemon.

## 3. `doup_core`: action events

- [x] 3.1 Add `ActionID` to `ActionPlanned` & `ActionFinished`, & the `ActionStarted`, `ActionStep` (with the step
      enum), `ToolStarted`, `ToolFinished` & `ActionOutput` events per design D3, re-exported from `lib.go`. Verify
      `pixi run -- go build ./...` across the workspace & existing tests pass.
- [x] 3.2 Reorder `applyUpdate` to take the `apply` slot before adding the worktree, emit `ActionStarted` & each step, &
      emit `ActionStarted` for closes & deletes when carried out, none for skips, not attempted actions or a dry run.
      Verify unit tests: with `apply_updates: 1` & two updates the second starts after the first is applied; steps
      arrive in order; a failing apply's last step is apply; a skip finishes without a start; a dry run starts nothing.
- [x] 3.3 Pass an `actionObserver` & the `repo` & `action` log attributes when starting a writable container per design
      D4, masking with `safeText`, cutting lines to 500 runes & throttling output per action (pending line flushed
      before `ToolFinished`, dropped at the next step). Verify unit tests with a fake ecosystem: tool start & finish
      carry image, command & exit code; 1000 lines within 1 s give lines at most 100 ms apart & the last before the
      finish; a configured secret in a line & command is masked; every action event lies between its start & finish.
- [x] 3.4 Document the new events & the action id in `projects/doup_core/README.md`. Verify the README names every event
      in `events.go`.

## 4. `doup_cli`: live rows & plain records

- [x] 4.1 Replace `repoProgress.action` with the per action state & counts of design D5, & draw the repo row's execute
      detail & the twoline action rows in `viewRows`, with `+N more running` when they don't fit. Verify golden tests: a
      tool running with its line, a plugin message, a push with no second row, queued actions counted & without rows, a
      short terminal, & a row wider than the terminal cut to width.
- [x] 4.2 Add action counts to `viewSummary` per design D5. Verify a golden test of 8 repos with 4 in execute showing
      `2/32 actions` & `(2 applying, 1 other, 27 queued)`.
- [x] 4.3 Add `action started` & `tool finished` records to the plain renderer per design D6, & no record for steps,
      tool starts or output lines. Verify unit tests in human & JSON formats: attributes, `event` names, warn for a
      non-zero exit & for no exit code, & a tool writing 50 lines gives one record.
- [x] 4.4 Add a test that a debug record is exported only when the level is debug or lower, per design D7 & the
      `cli/logging` delta. Verify it passes at the default level (not exported) & with `-vv` (exported).

## 5. `doup_cli`: preview

- [x] 5.1 Add the `execute` scenario per design D8 & list it. Verify the scenario validity test covers it, `pixi run --
      task run:preview-progress -- execute` shows queued counts, twoline rows & the failed update's permanent line, &
      `-- execute --progress plain` writes the `action started` & `tool finished` records with the failure at warn.

## 6. Integration

- [x] 6.1 Run `pixi run -- task lint` & `pixi run -- task test`, & `CGO_ENABLED=0 go build ./...` in `doup_host`,
      `doup_core` & `doup_cli`. Verify all pass.
- [x] 6.2 Run `task run:update` for real against this repo in a terminal, & again with `-- -vv`. Verify the execute
      stage shows action rows with tool lines & queued counts, `-vv` shows every tool line tagged with its repo &
      action, & the scrollback holds only results.

## Workflow follow-up

- Archive the change once implemented & verified, checking ADR-0044 is `accepted` & the ADR index is current.
