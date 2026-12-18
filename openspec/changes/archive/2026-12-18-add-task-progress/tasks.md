# Tasks

## 1. Decisions

- [x] 1.1 Record ADR-0042, "Report slow work as generic task events", as
      `docs/decisions/0042-report-slow-work-as-generic-task-events.md` with the `adr` skill, extending ADR-0030 (the
      task events, the throttle & the preview build tag), update `docs/decisions/README.md` & link it from ADR-0030 &
      design D1. Verify the index lists it, ADR-0030 links to it, & design D1's link to it resolves.

## 2. `doup_sandbox`: report image pulls

- [x] 2.1 Add `PullEvent` & `DockerOptions.PullProgress` per design D2, re-exported from `lib.go`, & make
      `dockerStrategy.pull` read the response's JSON messages instead of `Wait`, mapping layer messages onto parts with
      their bytes & ignoring extraction. Verify unit tests in `src/docker_images_test.go`, over recorded message streams
      (several layers, a layer without a size, an error message, a pull refused before any stream, a cancelled stream),
      for "Image pulled", "Mixed parts" (tentative then cached), "No separate completion", completion without prior
      progress, "Pull fails part way", malformed input, "Pull fails before it starts" & "No listener". Verify coded
      401/403/404 & uncoded stream errors with & without a listener, including error classification & original message.
      Run `pixi run -- task tidy` for the direct `errhttp` import.
- [x] 2.2 Share inspection & pull as one operation per D2. Extend the fake daemon to reflect successful pulls & replace
      the exact three-inspections assumption & sleep in `TestConcurrentPullsOfAnImageAreShared` with coordinated
      callers. Verify "Shared failure & later retry", "Image already present", "Local identity", "A caller gives up" (a
      second waiter succeeds), "One progress stream for concurrent pulls" & "Inspection fails".
- [x] 2.3 Document the listener in `projects/doup_sandbox/README.md`, including concurrency across pulls. Add
      `TestColdPullProgress` in `projects/doup_sandbox/tests` using `open`, `noReaper` & the BusyBox `image`. Run it
      alone before other tests on a fresh Linux VM with Docker Engine 28+ & an empty image store: `pixi run -- go test
      -count=1 -run '^TestColdPullProgress$' ./projects/doup_sandbox/tests`. Check start, part progress where supplied,
      successful end & a silent cached rerun. Respect the existing Docker gates & skip explicitly if the image is
      already present; never remove images. Verify a non-skipped run on the fresh VM.
- [x] 2.4 Add `ImagePullError.SafeCause()` per D1 & document it alongside the listener. Test typed failures,
      cancellation, deadline, removed local images, inspection failures & unclassified stream errors, verifying no raw
      error survives in the safe cause.

## 3. `doup_core`: the task events & their reporter

- [x] 3.1 Add `TaskID`, `TaskKind`, `TaskUnit`, `TaskStarted`, `TaskProgress` & `TaskFinished` to `src/events.go` per
      design D1, each event with its `Repo` (nil for shared work), `Total` on start & progress, re-exported with their
      constants from `lib.go`, & update the `Event` doc. Verify the package builds & `lib.go` exposes them.
- [x] 3.2 Implement D1's safe labels & pull error mapping in core, including the load & start paths in `src/plugins.go`.
      Verify masked labels, wrapped proxy & plugin pull failures, writable starts, preservation of safe caller context &
      unchanged non-image errors. Test "Denied plugin image" with & without an observer & "Missing local image". Check
      nested causes, not just printed text.
- [x] 3.3 Add the reporter in `src/tasks.go` per design D3: ids unique per pull (`pull:<n>`), the 100ms per task
      throttle with no timer that always passes the first update, known total once & finish, finishing children before
      their parent, & ending every open task as cancelled just before `RunFinished`, then dropping later events. Verify
      unit tests in `src/tasks_test.go` (a fake clock, no sleeping) for "Task updates are throttled", "A task with
      parts", "A task's life", "Failed pull" & "Run ends with a pull open", that a pull retried after a failure gets a
      new id, independent unknown totals, the exact 100ms boundary, & that nothing arrives after `RunFinished`.
- [x] 3.4 Wire the reporter into `openLoader` & run completion per D2-D3. Verify the injected opener captures
      `DockerOptions.PullProgress` only for owned runtimes ("Runtime given by the caller"). Replay scripted events
      alongside repo stages for "Plugin image pulled", "Tool image with a cached part", "Shared pull", "Shared task" &
      "Pull alongside repos" (never two observer calls at once, `go test -race`). Sandbox caching is covered by 2.2.
      Verify "Sensitive pull failure" per D1 against recorded events, including nested report errors & unwrapped causes.
- [x] 3.5 Report the lookup stage as a counted task in `repo.lookup` per design D3: only for a repo with dependencies,
      the total known at the start, a failed lookup counting, counted & reported under one lock, & failed with the
      cancellation when the stage is cancelled. Verify tests for "Forty dependencies", "A lookup fails", "Concurrent
      lookups" & "Lookup task" (every event names the repo), that a repo without dependencies reports no lookup task, &
      that the initial total precedes any result & cancellation excludes queued calls even when a slot frees at the same
      time (coordinate with channels, no sleeps). Update the exact event sequence, indexes & `repoOf` in
      `tests/progress_test.go` & verify it passes.
- [x] 3.6 Update the `core/progress` text in `projects/doup_core/README.md`. Verify it lists the task events & who
      reports them.

## 4. `doup_cli`: plain lines for tasks

- [x] 4.1 Add the task cases to `progress.line` in `cmd/progress.go` per design D4: a line on the start & finish of a
      top level task with no repo (failure with its reason, masked), naming its label in place of an origin, none for
      updates, children or a task of one repo, remembering only displayed tasks' labels by id until each finishes.
      Verify unit tests in `cmd/progress_test.go` for "Image pulled", "Pull fails" & "Lookup task" (a lookup task writes
      no line), that a child's finish writes no line, & that `-q` silences them.
- [x] 4.2 Test "Denied pull" in the CLI with a failed plugin report & matching task failure. Verify the safe cause on
      both streams, the stage & plugin in the report, & no raw diagnostics.
- [x] 4.3 Show the new lines in `projects/doup_cli/README.md`'s progress example. Verify the example matches the
      renderer's test output.

## 5. `doup_cli`: the mocked scenario preview

- [x] 5.1 Add `cmd/preview_scenarios.go` (`//go:build preview`) with `typical`, `many-repos`, `pulls`, `long-lookup`,
      `failed-pull`, `failed-repo`, `nothing-to-do` & `unknown-total`. Verify a tagged test plays deterministic valid
      event streams (starts before progress, children inside parents, one run start & end, nothing after the end).
- [x] 5.2 Add `cmd/preview.go` (`//go:build preview`) with the hidden `preview-progress [scenario]` command, `--list` &
      `--speed`, registered through `root.go`'s `extraCommands`, playing events through `newProgress(...).observe` &
      then `writeReport` with a mocked report, per design D5. Verify unit tests for "Play the default scenario", "List",
      "Unknown scenario", "Instant" & "Quiet", that playing every scenario at instant speed with no Docker host, in a
      temp working dir, creates no file ("No side effects"), & that a build without the tag has no such command
      ("Release build", a test tagged `!preview`).
- [x] 5.3 Add the tagged CLI unit & lint passes in `scripts/go-workspace.ts` per D5. Extend
      `scripts/go-workspace.test.ts` for the CLI-only selection, retained untagged passes & platform race flags. Verify
      the scenario validity test runs as part of `pixi run -- task test:unit`, & that `task test:unit` fails when a
      scenario is made invalid.
- [x] 5.4 Add `run:preview-progress` to `Taskfile.yaml` per design D5: builds with `-tags preview` to a temp path & runs
      it with `{{.CLI_ARGS}}`, needing no Docker, token or `gh`. Verify `pixi run -- task run:preview-progress` plays
      the default scenario, `-- --list` lists them, & `-- many-repos` plays that one.
- [x] 5.5 Document the command & the task in `projects/doup_cli/README.md`. Verify it names the scenarios & says it is
      only in builds with the `preview` tag.

## 6. Wrap up

- [x] 6.1 Via `pixi run --`, run `task tidy` if dependencies changed, `task lint`, `task test:unit`, `task
      test:integration` & `CGO_ENABLED=0 go build ./...` in each module touched. Verify all pass & `git --no-pager
      status` shows no stray changes.
- [x] 6.2 On the Linux VM from 2.3 with locked plugins absent, set `DOCKER_HOST=unix:///var/run/docker.sock` for both
      builds & runs, with no Docker context override. Run `pixi run -- task build:doup_cli:host build:doup_proxy:image`
      & check the dev proxy image is loaded there. From this checkout with the bot auth & secret settings of
      `run:update` but **no** `DOUP_REPO_*` overrides, run the built `projects/doup_cli/bin/doup-<os>-<arch> update
      --local --dry-run` directly. The `doup` wrapper & `run:update` use local images instead. Verify one start & one
      finish line on stderr per pulled plugin image, then none for those images on a cached repeat.
