---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
---

# Record architecture decisions with MADR alongside OpenSpec

## Context and Problem Statement

doup uses [OpenSpec](https://openspec.dev/) to describe how the system behaves. OpenSpec specs describe observable
behavior only; the "how" (languages, libraries, protocols) is kept out of them. Each OpenSpec change can record its
technical decisions in a `design.md`, but when the change is archived only its delta specs are merged into
`openspec/specs/`. The `design.md` is moved, with the rest of the change, into `openspec/changes/archive/`.

Many of doup's decisions (eg: the host language, the plugin architecture) outlive any single change. Where should they
live so they stay discoverable, carry a status and can be superseded?

## Decision Drivers

- Long lived, cross cutting decisions must be easy to find without digging through archived changes.
- Decisions need a status (proposed, accepted, superseded, …) and a way to supersede one another.
- Specs must stay about behavior, not technology choices.
- Must work well with agents, with minimal ceremony.

## Considered Options

- OpenSpec alone: decisions only in each change's `design.md`
- Put decisions in the OpenSpec specs
- Fork the OpenSpec schema to add an ADR artifact to every change
- MADR records in `docs/decisions/`, linked from OpenSpec changes

## Decision Outcome

Chosen option: "MADR records in `docs/decisions/`, linked from OpenSpec changes", because it is the only option that
keeps decisions durable and discoverable without polluting the specs or adding a per-change artifact that most changes
don't need.

The split is:

- **`openspec/specs/`**: what doup does (observable behavior).
- **`docs/decisions/`**: why doup is built the way it is (decisions that outlive a change or span capabilities).
- **`openspec/changes/<name>/design.md`**: how one change is built. When it makes a decision worth keeping, it records
  (or supersedes) an ADR with the `adr` skill and links to it, rather than restating it.

### Consequences

- Good, because decisions have one durable, indexed home with status & supersession.
- Good, because specs stay free of technology choices.
- Good, because no fork of the OpenSpec schema is needed; the link is a few rules in `openspec/config.yaml`.
- Bad, because there are two places to look, and a decision could be duplicated in `design.md` & an ADR. Mitigated by
  linking to the ADR instead of restating it.

### Confirmation

`openspec/config.yaml` tells agents to read `docs/decisions/` before planning a change, and to record lasting decisions
as ADRs. Reviews of OpenSpec changes check that `design.md` links to, rather than duplicates, any ADRs it creates.

## Pros and Cons of the Options

### OpenSpec alone

- Good, because there is nothing new to adopt.
- Bad, because decisions end up scattered across archived changes, with no status, index or supersession.

### Put decisions in the OpenSpec specs

- Bad, because it goes against OpenSpec's guidance; specs would mix behavior with implementation and go stale.

### Fork the OpenSpec schema to add an ADR artifact

- Good, because it would be enforced by the workflow.
- Bad, because ADRs are not per change; most changes make no lasting decision.
- Bad, because a forked schema must be maintained as OpenSpec evolves.

## More Information

- MADR: <https://adr.github.io/madr/>
- The `adr` skill (`.apm/skills/adr/`) creates, supersedes & indexes ADRs.
- Most of the initial ADRs were backfilled from [the origin story](../origin-story.md).
