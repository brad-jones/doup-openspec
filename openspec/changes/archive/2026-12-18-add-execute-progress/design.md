# Design

## Context

See [proposal.md](proposal.md) for why, & the delta specs for what. Why tool output now leaves the plugin, & why the
execute stage is reported as action events rather than tasks, is
[ADR-0044](../../../docs/decisions/0044-stream-tool-output-to-the-hosts-logs-and-to-progress-as-an-actions-latest-line.md).
This design is how. It builds on
[ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md),
[ADR-0042](../../../docs/decisions/0042-report-slow-work-as-generic-task-events.md) &
[ADR-0043](../../../docs/decisions/0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md).

What exists today:

- `doup_host/src/run.go`: `runTool` runs a tool with `doupsandbox.Spec.Output` left nil, & returns its buffered output
  to the plugin. `container.log` logs a plugin's `host.log` through `pluginLog`, masked. `douphost.Workspace` is just
  `Dir` & `ReadOnly`.
- `doup_sandbox`: `Spec.Output func(stream, line)` is called with each line as written, split on `\n` only.
- `doup_core/src/execute.go`: `repo.each` runs a goroutine per action; `applyUpdate` adds the worktree (clone lock),
  then `applyIn` takes the `apply` slot around starting the container & `ApplyUpdates`, then commits, pushes, fetches
  notes & calls the platform. `ActionPlanned` is emitted in `reconcile`, `ActionFinished` in `each`. Actions have no id.
- `doup_cli/cmd/progress_live.go`: `repoProgress.action` holds the last planned action & is cleared on any finish, which
  is the stale row in the execute stage.

A throwaway spike (in the session that planned this change, not in the repo) played a simulated execute stage of the 14
updates of a real run against this repo, with `apply_updates: 2`, the clone lock & `go` output with `\r` progress & ANSI
codes, through copies of the real region & styles. It compared three layouts; the user picked "twoline" (D5). It also
showed that `action started` at queue time is noise (14 records at once, 2 running), which led to D3.

## Goals / Non-Goals

**Goals:**

- A tool's output reaches the logs & the observer as it is written, masked & cleaned once, in the host.
- The observer stays cheap: output events are throttled in core, & a slow terminal never slows a tool (beyond `-vv`).
- Rows & records come from typed events; nothing in the CLI parses log text.

**Non-Goals:**

- Output of read-only containers (`discoverDeps`, `lookupVersions`, `fetchReleaseNotes`): they can't run tools.
- Splitting tool output on `\r` in the sandbox.
- A row per tool when a plugin runs tools concurrently: the action shows its latest.

## Decisions

### D1. The host reports a container's tools through an observer on `Workspace`

`douphost.Workspace` gains:

```go
// Observer, when set, is told of the container's tool runs & plugin messages, masked.
Observer ContainerObserver
// LogAttrs tag the host's records about the container's tools, eg: the repo & action.
LogAttrs []slog.Attr

type ContainerObserver interface {
	ToolStarted(image, command string) ToolObserver
	PluginLogged(level, message string)
}
type ToolObserver interface {
	Output(stream doupsandbox.Stream, line string)
	Finished(exitCode *int, reason string) // reason is runFailed's, empty on an exit
}
```

`runTool` builds the command text (entrypoint & command joined by spaces, an argument holding a space quoted), masks it,
calls `ToolStarted`, logs `tool started` at debug, & sets `Spec.Output` to a func that cleans the line (D2), masks it,
logs `tool output` at debug (`plugin`, `image`, `command`, `stream`, `line`, then `LogAttrs`) when the logger is enabled
for debug, & calls `Output` unless the line is blank. After the run it logs `tool finished` at debug (`exit_code`,
`took_ms`) & calls `Finished` with the exit code, or nil & the reason `runFailed` gives the plugin. The plugin still
gets `RunOutput` from the sandbox's buffers, unchanged & unmasked as today. `container.log` also calls `PluginLogged`
with the masked message. No span gets output: `plugin.run` keeps its attributes.

The observer is per container, so a `ToolObserver` per run keeps concurrent tools of one container apart.

Alternative: **a host-wide listener given to `douphost.Options`, keyed by workspace dir.** Core would map dirs back to
actions; the per container observer needs no mapping & no lookup per line.

### D2. Lines are cleaned in the host

`cleanLine` in `doup_host/src`: keep the text after the last `\r` that leaves anything but blanks & control sequences,
strip escape sequences with `ansi.Strip`, turn tabs into two spaces, drop other control runes, trim. A blank result is
logged as nothing & reported as nothing. Logged lines are not cut; core cuts reported lines to 500 runes (D4), as the
spec says, so a renderer's state stays bounded.

Cleaning in the host means the logs never hold escape codes either, so `-vv` in a terminal can't be garbled by a tool.

### D3. An action starts when it is carried out, & takes its slot first

Core's events gain an action id: `type ActionID int`, the action's index in the repo's plan, on `ActionPlanned`,
`ActionFinished` & every new event. New events, each with `Repo` & `Action ActionID`:

| Event           | Fields                                                                                                     |
| --------------- | ---------------------------------------------------------------------------------------------------------- |
| `ActionStarted` | `Action` (the `Action` value, for its label)                                                               |
| `ActionStep`    | `Step`: `StepWorktree`, `StepStart`, `StepApply`, `StepCommit`, `StepPush`, `StepNotes`, `StepPullRequest` |
| `ToolStarted`   | `Tool int` (a sequence within the action), `Image`, `Command`                                              |
| `ToolFinished`  | `Tool`, `ExitCode *int`, `Err error` (the reason, when it couldn't run)                                    |
| `ActionOutput`  | `Source` (`OutputTool` or `OutputPlugin`), `Line`                                                          |

`applyUpdate` takes the `apply` slot first, emits `ActionStarted`, then `StepWorktree`, adds the worktree, `StepStart`,
starts the container, `StepApply`, applies, & releases the slot. Then `StepCommit`, `StepPush`, `StepNotes` &
`StepPullRequest` around their work. Close & delete emit `ActionStarted` when `each` calls them. Skips & not attempted
deletes emit no start. A dry run returns before `each`, so starts nothing.

Holding the slot while the worktree is added (under the clone lock) costs a little throughput. In exchange, started
means running, the CLI can count queued actions as planned less started less finished without starting, & a queued
update holds no worktree.

Alternative: **start at the goroutine & report a `queued` step.** The spike did this; plain mode then wrote 14 `action
started` records at once with 2 running, & the CLI had to special case the step.

### D4. Core turns the host's reports into events, throttled

`hostEcosystem.Start` gains the observer & attributes: core's `Ecosystem.Start(ctx, dir, readOnly)` takes an options
struct with them. `applyIn` passes an `actionObserver{r, repo, id}` & `LogAttrs` of `repo` (the redacted origin) &
`action` (`Describe()`). Its methods run `safeText.mask` over the command & lines, cut lines to 500 runes, & emit
through the run's observer, so they keep its one-at-a-time ordering. A tool's `Finished` becomes `ToolFinished` with the
reason as an error, after the action's pending line.

Output is throttled per action the way tasks are, with no timer: a line is emitted when 100 ms or more have passed since
the last one emitted; otherwise it is held as pending, replacing any pending one. The pending line is emitted before the
tool's `ToolFinished`, or when the apply ends (a plugin message held back). Plugin messages go through the same
throttle, & the host cleans them like tool lines.

Every action event is emitted between `ActionStarted` & `ActionFinished` because they're all emitted from the action's
own goroutine, & the host's callbacks for its container end before `ApplyUpdates` returns (every tool is gone by then,
per `host/tools`).

### D5. The live view: twoline rows under the repo

`repoProgress` drops `action` & gains `planned int`, `started map[ActionID]bool`, `finished` & `failed` counts, &
`actions []*actionProgress` in start order (id, label, step, started at, tool command & started at, latest line &
source). The execute detail on the repo row is `done/planned actions`, `N failed`, `· N queued`.

Below a repo in execute, `viewRows` adds per action:

```text
⠙ golang.org/x/text v0.45.0         apply    8.1s
  ╰ go mod tidy go: found golang.org/x/mod v0.31.0  (in golang.org/x/mod)
```

The label is the dependency & its target for an update, `close PR #N` & `delete <branch>` otherwise, padded to the
widest in flight. The step is the step's name, padded, the elapsed time is since `ActionStarted`. The second row is
shown while a tool runs (its command, then the line, faint) or a plugin message is the latest line (just the line). A
`ToolFinished` clears the tool & line; an `ActionStep` clears the line. When rows don't fit the height, each repo keeps
its own row & as many action rows as fit, then `+N more running`.

`viewSummary` adds `N/M actions` & `(X applying, Y other, Z queued)`, applying being actions in `StepStart` or
`StepApply`.

Alternatives (from the spike): **column**, everything on one row, which cut the tool's line at 120 columns; **inline**,
which cut off the elapsed time.

### D6. Plain records

Two more rows in `progress_plain.go`'s table (ADR-0043's D6), with `event` `action_started` & `tool_finished`:

| Event           | Level                          | Message          | Attributes                                                                                  |
| --------------- | ------------------------------ | ---------------- | ------------------------------------------------------------------------------------------- |
| `ActionStarted` | info                           | `action started` | `repo`, `action`                                                                            |
| `ToolFinished`  | info, warn without exit code 0 | `tool finished`  | `repo`, `action`, `image`, `command`, `exit_code` (when set), `took_ms`, `error` (when set) |

`ToolFinished` doesn't carry the image or start time, so the plain renderer keeps each tool's `ToolStarted` until it
finishes, as it does for pulls. `ActionStep`, `ToolStarted` & `ActionOutput` write nothing.

### D7. Logs export at the log level

Nothing changes: `a.setup` already wraps the console & OTLP log handlers in one `newRedactHandler` at the chosen level.
A test pins it, for the new `cli/logging` requirement.

### D8. Preview

A new `execute` scenario in `preview_scenarios.go`: one repo with the 14 updates of the spike, `apply_updates` 2 played
by the timeline (each update's start after a slot frees), steps with the spike's durations, tools `go env GOVERSION`,
`go get` & `go mod tidy` writing the spike's lines, plugin messages, & `aws-sdk-go-v2`'s `go mod tidy` exiting 1. It
ends with a close & a delete. Its lines are scripted already clean, as events carry them; `cleanLine` is unit tested in
the host with the spike's raw lines.

## Risks / Trade-offs

- [A tool that draws progress with `\r` only & never ends the line] → Its line only updates when it does. `go` & most
  package managers end their lines when not on a terminal (tools have none). Accepted; the sandbox could split on `\r`
  later.
- [A direct plugin's secret printed by a tool now reaches the logs] → Masked by the same masker as its stderr, which is
  already logged (ADR-0044). With the proxy, tools only ever see placeholders.
- [`-vv` with a slow terminal slows tools] → The debug record is written synchronously from the sandbox's output copy,
  so a stalled stderr back-pressures the tool. Only at debug, & only as slow as the terminal. Accepted.
- [Masking every line costs CPU] → One `strings.Replacer` pass per line, & nothing at all is done for logging when the
  logger isn't enabled for debug.
- [Throttling hides a line that mattered] → Every line is still in the debug log, & a failing tool's error reaches the
  action's failure via the plugin.
- [Holding the apply slot during worktree adds] → The clone lock serialises worktree adds anyway; adding one takes well
  under a second next to an apply's many.

## Migration Plan

Rolling back is reverting the change: nothing is stored, & no config or plugin interface changes.

## Open Questions

- The exact labels, step names & styles can be tuned with `preview-progress execute` without changing the specs.
