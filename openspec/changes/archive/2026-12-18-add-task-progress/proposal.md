## Why

`doup update` goes quiet for long stretches: pulling the plugin images (and the tool images a plugin runs through
`host.run`) shows nothing, & looking up D dependencies' versions shows nothing until the first result. Today's progress
events (ADR-0030) are moments, so they can't say "12 of 40 done" or "layer 3 is at 60%", and nothing below `doup_core`
can report progress at all. We want the polished, live terminal experience ADR-0003 asks for, like `docker pull`'s rows
of layers, but that needs a progress contract with a start, updates & an end, & a way to try the rendering without
running a real update every time.

## What Changes

- Add three generic task events to `doup_core`: `TaskStarted`, `TaskProgress` & `TaskFinished`. A task has an id, an
  optional parent (so a pull has a child task per layer), a kind, a label, & a unit (bytes, count or none) with a done &
  a total, the total being unknown (0) when it is. Tasks are for long running work, which is usually network calls; this
  change reports image pulls & version lookups as tasks.
- Report image pulls as tasks, from `doup_sandbox` up through `doup_core`: a task per pull & a child per downloaded
  layer, from the Docker daemon's pull stream, which is discarded today. This covers the plugin images pulled when
  plugins are loaded & the tool images pulled by `host.run`, as both go through the same runtime.
- Report the lookup stage as a counted task (`done` of D dependencies), as the first producer that isn't a pull, to
  prove the generic shape.
- The plain line renderer shows the start & finish of a task done for no one repo, eg: a pull, as two lines per task (no
  ticks or child rows), so a pull is no longer silent in a non-terminal or CI log. A repo's lookup task gets no lines,
  as its stage already has one. The live renderer is a later change.
- Add a `preview-progress` command, built only with the `preview` build tag, that feeds a scripted, fully mocked
  scenario of events through the real renderer with realistic timing, & a `task run:preview-progress` that builds & runs
  it, so the rendering can be developed in isolation, without Docker, the network or a GitHub token.
- Record the decision to report slow work as generic task events, extending ADR-0030, as ADR-0042.

Out of scope: the live (redrawing) terminal renderer itself, tasks for clone, git branch inspection (already counted by
`BranchInspected`), & executing actions, & a `--json` event output.

## Capabilities

### New Capabilities

- `cli/progress-preview`: the `preview-progress` command: the mocked scenarios it can play & how it drives the renderer.

### Modified Capabilities

- `core/progress`: adds ordered, throttled task events with safe labels & failure reasons, including counted lookups.
- `core/update`: retain stage, plugin & action context but use safe causes instead of raw image diagnostics in reports.
- `sandbox/runtime`: adds that a pull reports its progress, per layer, to an optional listener.
- `cli/update`: show top level tasks for no single repo as start & finish lines, using the same safe causes as reports.

## Impact

- `projects/doup_sandbox`: the Docker strategy reads the pull stream instead of waiting on it; a new pull progress
  listener on `DockerOptions`.
- `projects/doup_core`: new events, a task reporter that throttles & serialises, the lookup stage's counter, & wiring
  the listener when core opens the runtime. A caller-supplied `Options.Runtime` is configured by the caller.
- `projects/doup_cli`: the plain renderer handles task events; a `preview` build tagged command & its scenarios. `doup
  init`'s dry run uses the same renderer, so shows the pull lines too.
- `Taskfile.yaml` adds `run:preview-progress`; `scripts/go-workspace.ts` adds preview-tagged CLI passes for `test:unit`
  & `lint` alongside the untagged passes.
- `docs/decisions/`: ADR-0042 & its index entry, & a link to it from ADR-0030.
