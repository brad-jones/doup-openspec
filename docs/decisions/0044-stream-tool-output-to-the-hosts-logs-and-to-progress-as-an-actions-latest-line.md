---
status: accepted
date: 2026-12-18
decision-makers: Brad Jones
tags:
  - host
  - cli
  - observability
---

# Stream tool output to the host's logs & to progress as an action's latest line

## Context and Problem Statement

An ecosystem plugin applies an update by running tools (eg: `go get`, `go mod tidy`) in containers through `host.run`
([ADR-0025](0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)). The host's design returned a
tool's output to its plugin only & never logged it, as defence in depth against secrets, so neither `-vv` nor the live
region ([ADR-0043](0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md)) shows anything of the execute
stage, where a real run spends most of its time. The events
([ADR-0030](0030-report-progress-as-typed-events-apart-from-logs.md)) also say nothing between an action planned & its
end. Should tool output leave the plugin, & how should the execute stage be reported?

## Decision Drivers

- A user must be able to see what a slow or failing update is doing, live, & in full at debug, as the Rust doup showed.
- No secret may reach a log, an event or a span, whether a plugin is proxied or direct
  ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md)).
- The renderer must place a tool under the action it runs for, & tell concurrent actions apart.
- Tool output is large & raw: it must not flood a CI log, a collector, or the observer.

## Considered Options

Where tool output goes:

- Logged by the host at debug, & reported to the caller as it is written
- Returned to the plugin only

How the execute stage is reported:

- Action events: an action's start, its steps, its tools & its latest output line
- Generic task events: a task per tool, with a new output event any task may have

## Decision Outcome

Chosen options: "logged by the host at debug, & reported to the caller", & "action events".

- The host logs every line a tool writes at debug, masked with the plugin's masker, tagged with the plugin, image,
  command, stream & attributes its starter gives the container (the repo & action). It never puts tool output in a span.
  Exported logs follow the log level, so a collector only gets tool output when debug was asked for.
- The host reports a writable container's tool starts, lines & ends, & its plugin's `host.log` messages, to a listener
  its starter gives it, masked. Core turns them into events, as ADR-0042 has producers below core report.
- An action is reported starting only when it is carried out, an update once it holds its `apply_updates` slot, then
  each step it enters, each tool with its image, command & exit code, & its latest output line, throttled to one every
  100 ms. Every event about an action identifies it within its repo.
- An output line is plain text: the text after its last carriage return, without control sequences, trimmed & cut to a
  bounded length. Unlike ADR-0042's labels it is a raw diagnostic, so it is never used as a label or a failure reason, &
  is shown only as the latest line of its action.

We rejected "returned to the plugin only", because the plugin's own standard error is already logged at debug through
the same masker, so a tool's output, which holds no more of a secret than its plugin, gained no protection from being
hidden. We rejected "generic task events", because a tool has no done or total to draw, must be placed under its action,
& has an exit code a task can't carry, so every renderer would need a tool case anyway, & plugin messages, which feed
the same line, aren't tasks.

### Consequences

- Good, because `-vv` shows every line of every tool, attributed to its repo & action, & the live region shows what each
  update is doing.
- Good, because an action's start means it is running, so a renderer can count those waiting their turn.
- Bad, because tool output now reaches the host's logs, so the masker is all that keeps a direct plugin's secret out of
  them, as it already is for its standard error.
- Bad, because the action events are a second family beside the generic tasks, to keep in step with the pipeline.
- Neutral, because a tool's image pull is still a generic pull task.

### Confirmation

Host tests that a tool's lines reach the listener & the debug log as written & masked, & still reach the plugin
unchanged; core tests of the action events' order & throttling; & the `preview-progress` `execute` scenario.

## More Information

Decided in the `add-execute-progress` OpenSpec change, after a throwaway spike of the live layouts. Changes the
`host/telemetry` requirement that a tool's output is never logged, from the `add-doup-host` change's design. Extends
[ADR-0042](0042-report-slow-work-as-generic-task-events.md) &
[ADR-0043](0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md) without superseding them.

Accepted once Brad Jones confirmed reporting tools as action events rather than as generic tasks, & an update waiting
for its `apply_updates` slot before its worktree is added, before implementing the change.
