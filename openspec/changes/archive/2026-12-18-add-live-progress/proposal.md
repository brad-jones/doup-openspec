# Proposal

## Why

`doup update` shows progress as one plain line per event. In a terminal that's noisy (a line per stage per repo), but
also silent where it matters: a pull shows only its start & end lines, & a lookup of 40 dependencies shows nothing until
it's done. The task events added by `add-task-progress` (ADR-0042) carry the bytes & counts for a live view, & the
`preview-progress` command lets us build one without Docker. Off a terminal, eg: in CI, today's untimestamped lines sit
among log records in a different format, so the log can't be read or parsed as one stream.

## What Changes

- In a terminal, progress is drawn live: permanent lines in the scrollback for results only (updates found, pulls done,
  actions done or failed, repos finished), & a live region below them, redrawn in place & cleared at the end:
  - for a run of up to 5 repos, a row per repo in progress (its stage, lookup count, branches inspected or the action
    being carried out, & how long it has taken), a row per pull in progress with a row per part downloading (a bar when
    its size is known), & a summary line;
  - for a run of 6 repos or more, a single summary line, which scales to any number of repos.
- Log records are written above the live region, never through it.
- After a first interrupt, the live region says it's stopping until the cleanup is done.
- Off a terminal, or with `--progress plain`, every progress event is a structured record in the log format: a
  timestamped human record, or a JSON record with `--log-format json`. Human log records are timestamped too there, so
  the whole of stderr is one stream of records.
- A global `--progress auto|tty|plain` flag overrides the choice: `auto`, the default, is live only when stderr is a
  terminal that can redraw & logs are human.
- `doup_core` logs the moments shown as progress (an update available, an action planned or done) at debug, not info, so
  `-v` doesn't show them twice.
- `preview-progress` plays scenarios in either mode through the same flags, & gains an interrupted scenario.
- Record the rendering decision as an ADR, amending ADR-0031's "progress is shown as plain lines".

Out of scope: a `--json` event output to stdout, & tasks for clone or actions.

## Capabilities

### New Capabilities

- `cli/progress`: how a command shows a run's progress on stderr: choosing live or plain, what the live region &
  scrollback show, the plain records, & how both mix with logs & interrupts.

### Modified Capabilities

- `cli/update`: its progress is shown as `cli/progress` defines; the task line rules move there.
- `cli/logging`: human records are timestamped off a terminal or with plain progress; progress is silenced as a whole by
  the quiet levels; moments shown as progress aren't also logged at info.
- `cli/progress-preview`: scenarios play in either progress mode through the global flags, & include an interrupted run.

## Impact

- `projects/doup_cli`: a live renderer (a redrawn region on stderr, drawn on a ticker from state the observer updates),
  a plain record renderer replacing `progress.line`, the `--progress` flag, a stderr writer that prints records above
  the region, timestamps on human logs off a terminal, & the preview command's interrupted scenario. `doup init`'s dry
  run uses the same renderer, so gets the same modes.
- `projects/doup_core`: three info logs (`update available`, `planned`, `done`) lowered to debug. No event changes.
- No new dependencies: lipgloss, bubbles (for bars & spinner frames) & `charmbracelet/x/term` are already used.
- `docs/decisions/`: a new ADR & its index entry, & a link to it from ADR-0031.
