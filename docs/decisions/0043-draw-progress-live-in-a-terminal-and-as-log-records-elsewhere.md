---
status: accepted
date: 2026-12-18
decision-makers: Brad Jones
tags:
  - cli
  - observability
---

# Draw progress live in a terminal & as log records elsewhere

## Context and Problem Statement

`doup update` shows a run's progress from typed events
([ADR-0030](0030-report-progress-as-typed-events-apart-from-logs.md),
[ADR-0042](0042-report-slow-work-as-generic-task-events.md)) as one plain line per event, which
[ADR-0031](0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md) left as the only rendering. In a
terminal that's a line per stage per repo, with nothing shown while a pull downloads or a lookup counts. Off a terminal,
eg: in CI, the lines sit untimestamped among log records in a different format. How should progress be drawn, in a
terminal & elsewhere?

## Decision Drivers

- A polished, live terminal experience ([ADR-0003](0003-build-the-cli-with-cobra-and-fang.md)), that scales from one
  repo to many.
- The scrollback & a CI log should hold what happened, not every step of how.
- Ctrl+C must stay a signal that cancels the run & waits for its cleanup, as `doup init`'s own spinner ensures.
- Logs & progress share stderr & must never split each other's output.
- A non-interactive log must be one stream that people & machines can read, timestamped.

## Considered Options

Layout in a terminal:

- Permanent result lines above, a live region below
- A live block per repo, collapsing to a line when the repo finishes
- A full screen dashboard

Drawing the live region:

- Our own region, redrawn on a ticker with cursor movement, styled with lipgloss & bubbles' bar
- A bubbletea program

Off a terminal:

- Every event as a structured record in the log format, timestamped
- Today's plain lines

## Decision Outcome

Chosen options: "Permanent result lines above, a live region below", drawn by "our own region", & "every event as a
structured record" off a terminal.

- In a terminal, only results (updates found, pulls done, actions done or failed, repos finished) become permanent
  lines. The region below shows the work in progress: for up to 5 repos a row per repo & a docker style row per pull
  part, for more a single summary line, which scales to any number of repos.
- The observer only updates state & prints permanent lines; a ticker draws the region, so a slow terminal never slows
  the run, as ADR-0030 expects of observers.
- Every write to stderr goes through the region, which clears itself, writes the line or log record above & redraws.
- Off a terminal, with `--log-format json`, or with `--progress plain`, every event is a record in the log format, &
  human log records gain a timestamp there. `--progress auto|tty|plain` overrides the choice.
- `doup_core` logs the moments shown as progress at debug, so `-v` shows them once. Failures keep their warn & error
  records, so `-q`, which silences progress, still shows them as they happen.

We rejected "a live block per repo", because blocks for many repos run past the terminal's height, & what is above the
screen can't be redrawn. We rejected "a full screen dashboard", because it leaves nothing in the scrollback. We rejected
"a bubbletea program", because it puts the terminal in raw mode, making Ctrl+C a key press rather than a signal, & owns
the output, which logs also write to. We rejected "today's plain lines" off a terminal, because they are untimestamped &
can't be parsed alongside the log records.

### Consequences

- Good, because a terminal shows live bytes & counts, & the scrollback keeps only what happened.
- Good, because a CI log is one timestamped stream of records, & with `--log-format json` one stream of JSON.
- Good, because no dependency is added: lipgloss, bubbles & charm's term package are already used.
- Bad, because we own the cursor arithmetic: a line wider than the terminal wraps & breaks it, so every row is cut to
  the terminal's width.
- Neutral, because progress records reuse the log format & levels but are progress, so they follow the progress rules
  (shown at `warn` & silenced by `-q`), not the log level.

### Confirmation

Golden tests of the region's frames & of the records for each event, the `preview-progress` scenarios in both modes, & a
manual run in a terminal on Linux, macOS & Windows.

## More Information

Amends [ADR-0031](0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md), which kept live progress
bars out of scope. Decided in the `add-live-progress` OpenSpec change, after comparing spikes of each layout.
