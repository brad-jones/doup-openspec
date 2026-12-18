# Design

## Context

See [proposal.md](proposal.md) for why, & the [cli/progress](specs/cli/progress/spec.md),
[cli/update](specs/cli/update/spec.md), [cli/logging](specs/cli/logging/spec.md) &
[cli/progress-preview](specs/cli/progress-preview/spec.md) specs for what. The decision to draw progress live in a
terminal & as log records elsewhere is
[ADR-0043](../../../docs/decisions/0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md); this design
is how.

What exists today, in `projects/doup_cli/cmd`:

- `progress.go`: `newProgress(w, profile, secrets, local).observe` turns each event into one plain line. It is installed
  by `update.go`, `init_token.go` (`doup init`'s dry run) & `preview.go`, each only when `a.showProgress()`.
- `root.go`: `a.stderr` is a `lockedWriter` shared by the console log handler & the progress lines. `a.setup` builds the
  console handler (`consoleHandler`: charm log for human, `slog.JSONHandler` for json), wrapped in
  `newRedactHandler(a.secrets, level, ...)`, which masks secrets & filters by level.
- `main.go`: `notifyContext` cancels the command's context on the first interrupt, then stops listening, so a second one
  kills the process straight away.
- `prompter.go` draws its own spinner frames rather than run bubbletea, to keep Ctrl+C a signal.
- `charm.land/bubbles/v2` (bar & spinner frames), `lipgloss/v2` & `charmbracelet/x/term` are already dependencies.

A throwaway spike of every layout considered (in the session that planned this change, not in the repo) proved the
approach below: a region redrawn on a ticker, logs printed above it, & records off a terminal.

## Goals / Non-Goals

**Goals:**

- Frames are a pure function of the state, the time & the terminal's size, so they are golden tested without a terminal.
- A slow or blocked terminal never slows the run: the observer never draws.
- Nothing is ever left on screen half drawn, & the cursor arithmetic can't drift.

**Non-Goals:**

- Detecting CI by env vars: no terminal on stderr already means plain.
- Reading keys, resizing gracefully mid-frame or an alternate screen.

## Decisions

### D1. Pick the mode once, in `setup`

`--progress` is a persistent root flag (`auto` default), validated in `a.setup` with the other usage errors. `setup`
resolves `a.liveProgress`: `tty` → true, `plain` → false, `auto` → stderr is a terminal (`term.IsTerminal` on its fd,
when the writer has one), `TERM` isn't `dumb` & `--log-format` is human. The console handler is built after this, so the
human handler can set `ReportTimestamp` with `TimeFormat` `2006-01-02T15:04:05.000Z07:00` when progress isn't live (RFC
3339 to the millisecond, so records from runners in other time zones compare). `NO_COLOR` affects styling only, never
the mode.

Alternative: **decide per command when installing the observer.** The log handler is built earlier, in `setup`, & needs
the same answer for its timestamps, so the decision lives in one place.

### D2. One constructor, two renderers

`newProgress` becomes `a.newProgress(ctx context.Context, local bool) progressRenderer`, with

```go
type progressRenderer interface {
	observe(doupcore.Event)
	close() // stops drawing & clears the region, before the report is written
}
```

It returns `nil` when `!a.showProgress()`, else a `liveProgress` or a `plainProgress`. The three call sites install
`observe` & call `close` once the run returns, before `writeReport`, whether or not `RunFinished` arrived (eg: local
mode failing before the run starts).

### D3. The region owns stderr while it is live

`lockedWriter` becomes `stderrWriter`, still the one writer of `a.stderr`, with an optional `region`. With no region,
writes pass through under its lock as today. While a region is attached, every write (log records, permanent lines,
fang's errors) goes to `region.println`: in one `Write`, move up the frame's height (`ESC[nA`, `\r`), clear to the end
of the screen (`ESC[J`), write the text, & redraw the last frame below it. `draw(frame)` does the same without text.
Every frame row is cut to the terminal's width minus one with `ansi.Truncate`, as a wrapped row would break the
arithmetic. A frame is cut to the terminal's height minus one. `close` erases the frame & detaches the region.

The cursor is left visible: a second Ctrl+C kills the process without any cleanup, & a hidden cursor would outlive it.

The size comes from `term.GetSize` on stderr's fd each frame (so a resize applies on the next frame), falling back to
80×24, eg: for `--progress tty` into a file. On Windows the console's virtual terminal processing is enabled when the
mode is picked (D1); if that fails, `auto` falls back to plain.

The region's own cursor control is written as is, whatever the colour profile, so `--progress tty` redraws even into a
file. Frame lines are styled for the profile by the live renderer before they are drawn (D4).

Alternative: **bubbletea.** Rejected by ADR-0043: raw mode makes Ctrl+C a key press, & it would own the writer logs use.

### D4. The live renderer: state in, frames out

`liveProgress.observe` updates a `progressState` under a mutex & prints the event's permanent line, if it has one,
through the region. It never draws. A goroutine started on attach draws every 80ms: lock, `view(state, now, width,
height)`, unlock, `region.draw`. `close` stops the goroutine & waits for it before erasing.

`progressState` tracks the run (total, done, failed, dry run, start), the repos in progress in start order (stage, when
started, lookup task, branches done & total, the action being carried out, updates found), the tasks by id, & the top
level pulls in progress with their parts. It is what the spike's `state.go` was. Permanent lines are the events the spec
lists, styled with the same symbols as `doup init`'s prompter (`◆` done, `▲` update, `■` failed, `●` planned), naming
the repo by its (redacted) origin & masked like every other line.

`view` picks the layout from `RunStarted.Repos`, once: at most 5 repos is `viewRows`, more is `viewSummary`.

- `viewRows`: per pull, a row with its label & bytes so far (of the sum of its parts' totals when every part's is
  known), then a row per part downloading, at most 4, each a bar of its total or a bouncing bar when unknown, then `+N
  more downloading, M complete`. Then a row per repo: spinner, short origin (no scheme, user or `.git`), stage, its
  detail (lookup bar & count & updates found, branches inspected, the action, or `waiting on images` in the plugins
  stage while a pull is in progress), elapsed time. Repo rows beyond the height become `+N more repos`. Last, a summary
  line: repos done of total, failed, elapsed.
- `viewSummary`: one line: spinner, a bar of repos done, `done/total repos`, failed, bytes pulled, each stage's count of
  repos (with the summed lookup count), elapsed.

A short origin is fine in the region, as it is never the only place a repo is named: its permanent lines use the origin.

Bars are bubbles' `progress.ViewAs`, spinner frames bubbles' `spinner.MiniDot.Frames`, picked by elapsed time so the
view stays pure. Styles go through the colorprofile writer as today, so `NO_COLOR` gives plain text.

### D5. Stopping

`a.newProgress` takes the command's context. The live renderer's goroutine sets `state.stopping` once the context is
done & the run hasn't finished; both views then end with `stopping, cleaning up…`. Plain progress writes nothing for it,
as the run's own records of cancelled repos follow.

### D6. The plain renderer writes records through the console handler

`plainProgress` holds a `*slog.Logger` over the same console handler the logs use, wrapped in `newRedactHandler` with
the lowest level, so records are masked but not filtered by the log level: the quiet levels already decided whether a
renderer exists. It is not given the telemetry handler, so progress isn't exported as logs. Each event's message &
attributes:

| Event                              | Level                           | Message            | Attributes                                                                         |
| ---------------------------------- | ------------------------------- | ------------------ | ---------------------------------------------------------------------------------- |
| `RunStarted`                       | info                            | `run started`      | `version`, `repos`, `dry_run`, `local`                                             |
| `RepoStarted`                      | info                            | `repo started`     | `repo`                                                                             |
| `StageEntered`                     | info                            | `stage`            | `repo`, `stage`                                                                    |
| `UpdateAvailable`                  | info                            | `update available` | `repo`, `plugin`, `dependency`, `registry`, `current`, `next`, `latest` (when set) |
| `BranchInspected`                  | info, warn with `error`         | `branch inspected` | `repo`, `branch`, `done`, `total`                                                  |
| `TaskStarted` (top level, no repo) | info                            | `pull started`     | `image`                                                                            |
| `TaskFinished` (same)              | info, error with `error`        | `pull finished`    | `image`, `bytes`, `took_ms`                                                        |
| `ActionPlanned`                    | info                            | `action planned`   | `repo`, `action`                                                                   |
| `ActionFinished`                   | info, error when failed         | `action finished`  | `repo`, `action`, `outcome`, `url` or `error`                                      |
| `RepoFinished`                     | info, error when not successful | `repo finished`    | `repo`, `outcome`, `took_ms`                                                       |
| `RunFinished`                      | info                            | `run finished`     | `repos`, `not_successful`, `took_ms`                                               |

With JSON logs each record also has `event`, the event's name in snake case (eg: `update_available`), so a reader can
tell progress from logs. Durations are integer milliseconds & sizes integer bytes, so JSON needs no parsing of units.
Errors are the whole chain, as today. The plain renderer keeps only what the events don't carry (a pull's label & bytes,
start times), as `progress.tasks` does today.

Alternative: **today's lines with a timestamp prefix.** Simpler, but the human & JSON outputs would differ in shape &
neither could be parsed alongside the logs.

### D7. Core logs the shown moments at debug

`repo.go`'s `update available` & `planned`, & `execute.go`'s `done` become `DebugContext`. Failures (`failed <action>`,
a branch that couldn't be compared, a repo that couldn't be updated) keep their warn & error records, so `-q`, which
silences progress, still shows them live; by default they appear both as a record & as progress, which is accepted.
Nothing else in core changes.

### D8. Preview

`preview.go` calls `a.newProgress(ctx, false)`, so `--progress`, `--log-format` & `-q` apply as to `doup update` with no
flag of its own. `scenario` gains `interruptAt time.Duration`; when set, the preview gives the renderer a context it
cancels at that point of the playback (the playback's own context is unaffected), & the new `interrupted` scenario
(three repos, interrupted in lookup, ending with the repos cancelled) uses it. The scenario validity test covers it like
the rest.

## Risks / Trade-offs

- [Cursor arithmetic drifts, eg: a wide rune or a wrapped line] → Every row is truncated by display width with
  `ansi.Truncate`; permanent lines may wrap freely as they are never redrawn. Golden tests include wide rows.
- [A terminal resize between frames leaves a stale frame] → The next frame erases by the height it drew & redraws at the
  new width; a shrink can leave one stale row in some terminals, which the next permanent line scrolls away. Accepted.
- [Windows consoles without virtual terminal processing] → Enabled when the mode is picked; `auto` falls back to plain
  if it can't be. Covered by the manual check on Windows (tier 2, ADR-0032).
- [Progress records look like logs but ignore the log level] → Documented in ADR-0043 & the `cli/logging` spec; `-q`
  still silences them.
- [The draw goroutine races the observer] → Both go through `progressState`'s mutex & the region's lock, never one
  inside the other's critical section; `go test -race` runs over the preview scenarios at instant speed.

## Migration Plan

Rolling back is reverting the change: nothing is stored, & the events are unchanged.

## Open Questions

- The exact styling (colours, symbols, bar width) can be tuned with `preview-progress` without changing the specs.
