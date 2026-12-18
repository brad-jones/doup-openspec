# Proposal

## Why

A real `doup update` spends most of its time in the execute stage. There it builds each update in a writable plugin
container that runs tools (`go get`, `go mod tidy`, ...) through `host.run`. Yet the live region shows a single spinner
with a stale action, & no log level shows what the tools print. `ActionPlanned` is emitted in the plan stage, so the row
shows the last action planned whether or not it runs, & it blanks when the first of many actions finishes. A tool's
output goes back to its plugin only, by a `host/telemetry` requirement, so even `-vv` can't show why `go mod tidy` is
slow or failing. The original Rust doup showed it.

## What Changes

- Core reports each action as it really starts (once it holds its `apply_updates` slot, for an update), each step it
  goes through (worktree, starting the plugin, apply, commit, push, release notes, pull request, close, delete), each
  tool its plugin runs, & the latest line a tool prints or the plugin logs while applying.
- Every event about an action identifies it within its repo, so the events of actions carried out at once can be told
  apart.
- An update waits for its `apply_updates` slot before its worktree is added, so an action reported started is never just
  waiting.
- The host reports a writable container's tool runs & output lines, & its plugin's messages, to the caller that started
  it. It logs every tool output line at debug, masked & tagged with the plugin, image, command, stream & the caller's
  attributes (the repo & action). It still never puts tool output in a span.
- Live progress, for a run of up to 5 repos: under each repo in execute, a row per action in flight with its step & how
  long it has taken. While a tool runs or the plugin logs, a row beneath shows the tool & its latest line. The repo's
  row says how many actions are done, failed & queued.
- Live progress, for a run of 6 repos or more: the summary line adds actions done of all, & how many are applying,
  otherwise in flight & queued.
- Plain progress adds an `action started` record & a `tool finished` record per tool run (image, command, exit code,
  duration). There is no record per output line or step.
- Exported logs follow the log level, so tool output is only exported when debug logging was asked for.
- `preview-progress` gains an `execute` scenario: actions queued on `apply_updates`, tools printing output with progress
  noise, & a failing tool.
- Record the decision to stream tool output to the host's logs & to progress as an ADR. It amends the host's "tool
  output is never logged" & adds a rule for output lines alongside ADR-0042's safe labels.

Out of scope: output of read-only containers (discovery & lookup run no tools), a `--json` event stream, & hints for
tuning `concurrency.apply_updates`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `core/progress`: events cover actions starting, their steps, their tools & their latest output line. Events about an
  action identify it within its repo, & output lines are masked & cleaned of terminal control sequences.
- `cli/progress`: the execute rows & their tool lines, the queued count, the large run's action counts, & plain `action
  started` & `tool finished` records.
- `cli/logging`: exported logs are filtered by the log level like written ones.
- `cli/progress-preview`: the scenarios include an execute stage with tool output.
- `host/tools`: a tool's runs & output lines are reported, as it runs, to whoever started its plugin's container, with
  the plugin's messages.
- `host/telemetry`: tool output is logged at debug, masked & tagged, but still never put in a span.

## Impact

- `projects/doup_host`: a container observer & log attributes on `Workspace`, the tool runner setting the sandbox's
  `Spec.Output`, cleaning output lines of control sequences, & passing plugin `host.log` messages to the observer too.
- `projects/doup_core`: new events (`ActionStarted`, `ActionStep`, `ToolStarted`, `ToolFinished`, `ActionOutput`) & an
  action id on action events, `execute.go` taking the apply slot before adding the worktree & reporting steps, &
  `plugins.go` passing an observer & the repo & action attributes when starting a writable container.
- `projects/doup_cli`: progress state & views for action rows, the plain records, & the preview's `execute` scenario.
- `docs/decisions/`: ADR-0044 & its index entry.
- No new third party modules: `doup_host` gains `charmbracelet/x/ansi`, which `doup_cli` already uses.
