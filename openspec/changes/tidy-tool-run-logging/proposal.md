# Proposal

## Why

A CI run's log (plain progress) is hard to read once a plugin runs many tools. The Go ecosystem plugin runs its checks
in each module of a `go.work`, so an update of doup's own repo (37 modules) writes well over a hundred `tool finished`
records at info. They drown out the records people look for (`action started`, `action finished`, `repo finished`), &
they look like duplicates, as nothing in a record says which directory its tool ran in (issue #85). Some of the Go
plugin's checks also repeat, once per workspace member, an answer that is the same for every member.

## What Changes

- **Every tool record names its working dir.** The host tells whoever started a container the working dir of each tool
  it runs, alongside its image & command. Plain progress's `tool finished` record gets a `dir` attribute, & so do the
  host's debug `tool started`, `tool output` & `tool finished` logs. The dir is the tool's working dir in its container,
  eg: `/workspace/projects/doup_cli`, the same path the Go plugin's own errors use.
- **A tool that exits with code 0 has no plain progress record.** Plain progress records a tool only when it exits
  non-zero, couldn't be run or was killed, at warn, as today. A successful tool's end is still on standard error at
  `-vv`, as the host's existing debug `tool finished` log, which now names its dir.
- **Live progress doesn't change.** The region & the permanent lines in a terminal stay as they are. The only change a
  terminal shows is the `dir` attribute on the debug records `-vv` already shows.
- **The Go plugin checks a workspace's selected target once.** Every member of a workspace shares the workspace's one
  build list, so checking which version of the target the workspace selects gives the same answer in each member. It is
  now checked once per affected workspace instead of once per member. The checks that look doubled in issue #85 are
  otherwise both needed & stay: each affected module is checked on its own (`GOWORK=off`) & again inside its workspace,
  as the Go plugin's "Maintain affected graphs" requirement asks for both.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli/progress`: plain progress has no record for a tool that exits with code 0, & a tool's record names its working
  dir.
- `cli/progress-preview`: the `execute` scenario's plain records follow suit: only its failing tool has a `tool
  finished` record.
- `core/progress`: a tool's reported start includes its working dir.
- `host/tools`: a tool's start, as reported to its container's starter, includes its working dir.
- `host/telemetry`: the host's debug records of a tool's start, output & end are tagged with its working dir.
- `ecosystem-go/updates`: a workspace's selected version of the target is checked once per workspace, not once per
  member.

## Impact

- `projects/doup_host`: `ContainerObserver.ToolStarted` takes the tool's working dir; the `tool started`, `tool output`
  & `tool finished` debug logs carry `dir`. Its README & tests.
- `projects/doup_core`: `ToolStarted` gets a `Dir` field, masked like the image & command; its README's event table.
- `projects/doup_cli`: `progress_plain.go` drops the record of a tool that exited with code 0 & adds `dir` to the rest;
  `preview_scenarios.go` fills in `Dir`; progress & preview tests; the README's plain progress section.
  `progress_live.go` is untouched.
- `projects/doup_plugins/ecosystem/go`: `maintain` in `cmd/tools.go` checks a workspace's selected target once; a unit
  test counts the tool runs of a workspace update.
- No new dependencies, & no change to the plugin interface (`host.run` already takes a working dir).
