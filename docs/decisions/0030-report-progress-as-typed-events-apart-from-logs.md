---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - core
  - cli
  - observability
---

# Report progress as typed events, apart from logs

## Context and Problem Statement

`doup_core` runs the update pipeline over many repos at once, & `doup_cli` must show its progress with a polished
terminal experience ([ADR-0003](0003-build-the-cli-with-cobra-and-fang.md)), eg: a line per repo, its current stage,
spinners while branches are inspected, & each action as it is planned & done. Logs & spans already go through slog &
OpenTelemetry ([ADR-0011](0011-log-with-slog-and-trace-with-opentelemetry.md)). How should the CLI, or any other caller,
learn what a run is doing?

## Decision Drivers

- The UI must not break when a log message is reworded or an attribute renamed.
- Logs & spans are for diagnosing doup, & should stay free to change with that purpose in mind.
- Repos run concurrently, so their progress interleaves & must be told apart.
- The UI should be testable without parsing log output, & leave room for other renderings, eg: a `--json` mode.

## Considered Options

- Typed events delivered to an observer, with slog & OpenTelemetry kept for diagnostics
- Logs only: the CLI renders progress from slog records (or spans)
- No live progress: the CLI only renders the final report

## Decision Outcome

Chosen option: "Typed events delivered to an observer, with slog & OpenTelemetry kept for diagnostics", because it gives
the UI a stable, typed contract while leaving logs free to serve diagnosis.

- A run takes an optional observer. It is told of the run's start & end, each repo's start, stages & end, available
  updates, git branch inspection progress, & each action planned & finished.
- The observer is never called concurrently, & each repo's events arrive in order, so a renderer needs no locking.
- Every event about a repo identifies it, its origin redacted, & no event holds a secret.
- Logs & spans carry the same work as before, for `-v` output & export, but no UI depends on their wording.

### Consequences

- Good, because the CLI renders from types the compiler checks, not from log text.
- Good, because the pipeline's progress can be asserted in tests by recording events.
- Good, because a machine readable output mode is a matter of encoding the events.
- Bad, because events & logs describe much the same moments, so both must be kept up to date when the pipeline changes.
- Neutral, because a slow observer slows the run, as calls are serialised. Observers are expected to only update state &
  render elsewhere.

## Pros and Cons of the Options

### Logs only

What the Rust version (`tracing` spans driving spinners) & doup-bun (LogTape records) did.

- Good, because there is no second surface to design.
- Bad, because the UI depends on message text & attribute names, which change for diagnostic reasons.
- Bad, because the CLI must install & interpret a log handler to render progress.

### No live progress

- Good, because it is the simplest.
- Bad, because a run over many repos can take minutes with nothing shown, which isn't a polished experience.

## More Information

Decided while planning the `add-doup-core` OpenSpec change. Its `core/progress` spec defines the events' behaviour & its
design the Go types.

[ADR-0042](0042-report-slow-work-as-generic-task-events.md) extends the events with generic tasks for slow work.
