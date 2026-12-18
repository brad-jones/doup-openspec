---
status: accepted
date: 2026-12-18
decision-makers: Brad Jones
tags:
  - core
  - cli
  - observability
---

# Report slow work as generic task events

## Context and Problem Statement

[ADR-0030](0030-report-progress-as-typed-events-apart-from-logs.md) reports a run as typed events, each a moment. Image
pulls & version lookups are slow, & `doup update` shows nothing while they run. They need a start, updates with a count
& an end, & the work happens below `doup_core`, which can't know about events. How should slow work be reported?

## Decision Drivers

- A producer anywhere below `doup_core` must be able to report work without knowing about the CLI or events.
- A chatty producer must not slow a run down, as the observer is called one event at a time.
- A renderer must be able to style different kinds of work without a case per producer.

## Considered Options

- Three generic task events (started, progress, finished) with a parent, a kind & a unit
- A typed event per kind of work
- One event with a state field

## Decision Outcome

Chosen option: "Three generic task events", extending ADR-0030's events.

- `TaskStarted`, `TaskProgress` & `TaskFinished` carry an opaque id, an optional parent, the repo the work is for (none
  when shared), a kind, a safe label, a unit & a done & total, a total of 0 being unknown.
- Producers below core report through a plain listener (eg: the sandbox's pull listener), & core turns it into task
  events, so the sandbox never imports core.
- Core throttles progress per task to one update every 100ms, with no timer, & ends every open task before the run's end
  so nothing arrives after it.
- Labels & failure reasons are safe: no credentials, secrets or raw runtime diagnostics.
- A build tagged `preview` command plays scripted events through the real renderer, so rendering is developed without
  Docker or a network.

### Consequences

- Good, because a new producer needs no new event type or renderer case.
- Good, because throttling lives in one place, not in every observer.
- Bad, because a renderer must derive overall figures (eg: a pull's total) from the child tasks.

## Pros and Cons of the Options

### A typed event per kind

- Good, because it is closer to ADR-0030's literal text.
- Bad, because every producer adds a type & the renderer a case, to draw what is always a gauge.

### One event with a state field

- Good, because there are fewer types.
- Bad, because invalid states (progress before start) become representable.

## More Information

Extends [ADR-0030](0030-report-progress-as-typed-events-apart-from-logs.md). Decided in the `add-task-progress` OpenSpec
change.
