---
description: Where architecture decisions are recorded & how they relate to OpenSpec.
applyTo: "**"
---

### Architecture Decision Records

Decisions about **why** doup is built the way it is (languages, libraries, protocols, architecture) are recorded as
[MADR](https://adr.github.io/madr/) ADRs in `docs/decisions/`, indexed by `docs/decisions/README.md`. They complement
OpenSpec:

- `openspec/specs/` says **what** doup does (observable behavior). Keep technology choices out of specs.
- `docs/decisions/` says **why** doup is built the way it is, for decisions that outlive a single change.
- `openspec/changes/<name>/design.md` says **how** one change is built, & links to the ADRs it creates or relies on.

Read the relevant ADRs before planning or building a change. Do not contradict an `accepted` ADR; supersede it instead.
Use the `adr` skill to create, accept, reject or supersede ADRs.
