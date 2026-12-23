# Design

## Context

See proposal.md for why. Today:

- **The host reports each tool run twice.** `doup_host`'s `toolReport` (`src/run.go`) logs `tool started`, each `tool
  output` line & `tool finished` at debug, tagged with the plugin, image, command & the container's `LogAttrs` (core
  gives the repo & action). It also tells the container's `Workspace.Observer`: `ContainerObserver.ToolStarted(image,
  command)` & then the returned `ToolObserver`'s `Output` & `Finished`
  ([ADR-0044](../../../docs/decisions/0044-stream-tool-output-to-the-hosts-logs-and-to-progress-as-an-actions-latest-line.md)).
  The tool's working dir is `request.WorkingDir`, defaulting to `/workspace`, & is told to neither.
- **Core turns the observer calls into events.** `doup_core`'s `actionReport` (`src/action_report.go`) emits
  `ToolStarted{Repo, Action, Tool, Image, Command}`, masked, & `ToolFinished{Repo, Action, Tool, ExitCode, Err}`.
- **Plain progress records every tool's end.** `doup_cli`'s `plainProgress` (`cmd/progress_plain.go`) keeps the image,
  command & start time from `ToolStarted`, & writes `tool finished` at info for exit code 0 & warn otherwise. Its logger
  isn't filtered by the log level: plain progress follows the progress rules, shown at `warn` & silenced by `-q`
  ([ADR-0043](../../../docs/decisions/0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md)). So at the
  default level every successful tool is an info record, & at `-vv` it is there twice: the progress record & the host's
  debug log.
- **Live progress** (`cmd/progress_live.go`) draws a tool's command & latest line in the region, & gives a tool no
  permanent line.
- **The Go plugin's checks.** `maintain` (`projects/doup_plugins/ecosystem/go/cmd/tools.go`) ends with a loop over every
  affected `go.mod` & `go.work`. A `go.mod` is checked on its own (`GOWORK=off`): `go list -deps -test ./...`, then, if
  it declares the target, `go list -m -f {{.Version}} <target>`. A `go.work` is checked in workspace mode, by running
  both in **every** member's dir. So a module that is in an affected workspace has each command run twice, once per
  mode: 74 of each for doup's own 37 modules (issue #85's PR #76).

## Goals / Non-Goals

**Goals:**

- A tool's record, in plain progress or the host's logs, says which dir it ran in.
- A CI log has a record for a tool only when it went wrong, unless debug was asked for.
- Nothing a terminal shows changes, beyond the `dir` attribute on the debug records `-vv` shows.
- A workspace's selected version of the target is checked once, not once per member.

**Non-Goals:**

- Running a workspace's per-member package loads as one `go list` over every member. They load different packages, so
  they aren't repeats, & one run would lose which member a failure was in. A follow-up can weigh that (see Risks).
- Dropping either the standalone or the workspace pass of the Go plugin's checks. `ecosystem-go/updates`' "Maintain
  affected graphs" needs both: each module tidy on its own where it can be, & the workspace resolving.
- A dir relative to the worktree, or a module name, in the records.
- Changing any other plain progress record, or the log levels of `action started`, `action finished` & `repo finished`.

## Decisions

### 1. The host tells the observer the tool's working dir

`ContainerObserver.ToolStarted(image, command string)` becomes `ToolStarted(image, command, dir string)`, given the
working dir the tool runs in (`request.WorkingDir`, or `/workspace`), masked like the image & command. Core's
`ToolStarted` event gets a `Dir string` field, which `actionReport` masks & fills in. The host's `startReport` adds
`dir` to the attributes it tags its logger with, so `tool started`, every `tool output` line & `tool finished` carry it.

- **Rejected: a separate observer call, or putting the dir on `ToolFinished`.** The dir is known when the tool starts &
  doesn't change, like its image & command, so it belongs with them. Renderers that want it at the end keep it from the
  start, as plain progress already does for the image & command.
- **Rejected: the dir relative to the worktree (eg: `projects/doup_cli`).** A tool may run outside `/workspace` (eg: in
  `/container-cache`), so a relative path would need a second form for those. The container path is also what the Go
  plugin's own errors already say (`go mod tidy in /workspace/lib`), so a failure's record & its error name the same
  place.
- **Rejected: a `module` attribute.** The host & core don't know what a module is; only the ecosystem plugin does, & its
  dir already identifies the module for every ecosystem whose tools run in a project's dir.

### 2. Plain progress records a tool only when it didn't exit with code 0

`plainProgress.toolFinished` still forgets the tool on its end, but writes no record when `ExitCode` is 0. Every other
end (a non-zero exit, or no exit code because it couldn't be run or was killed) keeps its warn record, now with `dir`. A
successful tool is then on standard error only at `-vv`, as the host's existing debug `tool finished` log, which names
the repo, action, plugin, image, command, dir, exit code & `took_ms`.

- **Rejected: a plain progress record at debug, written only when the log level is debug or more verbose.** At `-vv` the
  host's debug `tool finished` log is already there, so the run would show each successful tool twice, which is what
  `cli/logging`'s "Progress isn't logged twice" avoids for info. Plain progress would also need to know the log level,
  which ADR-0043 keeps out of it.
- **Rejected: leaving it at info.** It is the noise the issue is about.
- **Kept: the record of a failed tool.** It is a warning `-q` silences along with progress, but it is what tells a CI
  log's reader which command in which dir went wrong, before the action's own `action finished` error.

This extends `cli/progress`' "Plain progress skips the noise", which already has no record for a tool's start, an
action's steps or an output line, by one more kind of event. ADR-0043 settles the format of plain progress (a record in
the log format, following the progress rules rather than the log level), not which events get a record, so this doesn't
contradict it & needs no ADR of its own.

### 3. Live progress ignores the dir

`liveProgress` handles `ToolStarted` as it does today & reads no `Dir`. `preview-progress`'s scenarios fill in `Dir`
(`/workspace`, which their scripted error already names) so plain previews show it.

### 4. The Go plugin checks a workspace's selected target once

In workspace mode, every member is a main module of one build list, so `go list -m -f {{.Version}} <target>` gives the
same answer in every member's dir. `maintain` runs it once per affected `go.work`, in the dir of the first member (in
the sorted order it already uses) that declares the target the way the per-member check is gated today, & fails with
`InvalidWorkspace` naming the `go.work` when the workspace selects another version. The standalone check of each
`go.mod` (`GOWORK=off`), & both modes' `go list -deps -test ./...` per member, stay as they are.

- **Rejected: running it in the `go.work`'s own dir.** That dir may not be in any module, & the per-member gate is what
  says the check applies at all. The first declaring member keeps the command exactly as it runs today.
- **Rejected: dropping the workspace-mode `go list -deps -test ./...` per member.** Each loads a different member's
  packages against the workspace's build list, which the standalone pass doesn't (a workspace-only link only resolves
  there), so neither pass repeats the other.

For doup's own repo, a module update that touches all 37 modules then runs 37 + 1 version checks instead of 74, & the
package loads stay at 74.

### ADRs

This change records no new ADR & supersedes none. It relies on
[ADR-0043](../../../docs/decisions/0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md) (plain
progress follows the progress rules, not the log level),
[ADR-0044](../../../docs/decisions/0044-stream-tool-output-to-the-hosts-logs-and-to-progress-as-an-actions-latest-line.md)
(the host logs a tool's run at debug & reports it to the container's starter) &
[ADR-0027](../../../docs/decisions/0027-discover-go-modules-natively-and-apply-with-the-go-toolchain.md) (the Go plugin
verifies module & workspace results with Go). Decision 1 adds a detail to what ADR-0044 already reports, Decision 2 adds
to what `cli/progress` already lets plain progress skip as noise, within ADR-0043's record format, & Decision 4 is how
this change builds the Go plugin's checks. None of them is a new choice that outlives the change, so they stay here & in
the specs.

## Risks / Trade-offs

- [A successful tool leaves no trace in a default-level CI log] → The action's `action started` & `action finished`
  records still bound it, & `-vv` (or `DOUP_LOG=debug`) shows every tool, with its dir & time. A slow but successful
  tool is only visible at debug; that is the trade the issue asks for.
- [Changing `ContainerObserver` & core's `ToolStarted` breaks their callers] → There are three implementers: core's
  `actionReport` & two test observers in `doup_host` (`src/run_test.go`, `tests/e2e/tools_test.go`). No plugin sees it;
  `host.run`'s interface is unchanged. Core's own tests also call `ToolStarted` (`src/action_report_test.go`,
  `tests/fakes_test.go`) & check the whole event (`tests/progress_test.go`), so they are updated with it (task 2.1).
- [A workspace's version check now names the `go.work`, not a member] → Correct, as the selection is the workspace's.
  The standalone check of each module still names the module.
- [The per-member package loads in workspace mode still run once per member] → They can't be dropped without losing a
  check (Decision 4). Batching them into one `go list` with every member's pattern is a possible follow-up, at the cost
  of a failure no longer saying which member's dir it ran in.
- [Other workspace-mode checks also share the workspace's build list] → The migrated-package check of a major upgrade
  (`go list -mod=readonly -e -find ... <pkg>`) still runs in every member that imports the package, & in workspace mode
  answers the same in each. It only runs for major migrations, so it is left as it is; running it once per workspace &
  package is a follow-up, like batching the package loads.
- [Review round 1 suggested changing `host/tools`' "A tool's run is reported to its container's starter" instead of
  adding a requirement] → Declined: that requirement's text is already near 500 characters, & adding the dir to it takes
  it over the limit `openspec validate --strict` enforces for requirement text. A separate requirement, "A tool's
  reported start names its working dir", states the one new behavior on its own, as the spec rules ask; the existing
  requirement's "image & command" stays true, as it never claimed to be the whole list.
- [Review round 1 suggested moving or dropping `cli/progress`' "Live progress unchanged" scenario] → Declined: keeping
  the interactive output unchanged is a constraint of issue #85, & the scenario pins it next to the requirement whose
  change could break it. Moving it under a live progress requirement would mean rewriting an unrelated requirement in
  this change.

## Migration Plan

Nothing to migrate. Rolling back is reverting the change: the observer goes back to `ToolStarted(image, command)` &
plain progress to an info record per successful tool.
