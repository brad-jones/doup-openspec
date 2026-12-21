---
status: accepted
date: 2026-12-22
decision-makers: Brad Jones
tags:
  - ci
  - automation
  - ai
---

# Resolve Codex review threads with a read-only AI SDK agent on OpenCode

## Context and Problem Statement

The Copilot & Claude PR reviewers resolve their own review threads once an issue is fixed. The Codex reviewer does not,
so its threads pile up across the repeated `@codex review` requests in `.github/workflows/pr-checks.yaml`. Something has
to judge whether a Codex thread is resolved & close it, before the next Codex review is requested. Judging needs reading
the thread, the replies & the current code, so it is a task for a model. What should drive it, & how far should it be
trusted?

## Decision Drivers

- A wrongly closed thread hides a real problem, while a thread left open is only noise.
- It runs in CI on every PR push, so it must be cheap & must never block the review job.
- The repo's automation is TypeScript on Bun ([scripts/](../../scripts/)), & `OPENCODE_API_KEY` is already a secret.

## Considered Options

- A Bun script using the Vercel AI SDK `ToolLoopAgent` against OpenCode's OpenAI compatible endpoint, where the script
  alone resolves threads
- The same, but with the agent given a `resolveReviewThread` tool
- A Claude Code Action step, as the Claude review job does
- Resolve every Codex thread unconditionally

## Decision Outcome

Chosen option: "A Bun script using the AI SDK `ToolLoopAgent` against OpenCode, where the script alone resolves
threads", because it fits the repo's tooling, uses a cheap text model from the secret we already have, & keeps the model
read only.

- `scripts/codex-resolve.ts` fetches the open threads a Codex bot started (never other reviewers' threads), & for each
  one an agent with read only tools (the PR's per file diff, file content at the head commit, the commits) investigates
  & writes an analysis. A second call without tools turns it into a `{ resolved, reason }` verdict, as not every model
  supports structured output alongside tool calls.
- Only an explicit `resolved: true` verdict makes the script call `resolveReviewThread`. Anything else, including a
  failure, leaves the thread open. The agent is told that doubt means open.
- Inference goes through `@ai-sdk/openai-compatible` at OpenCode, so any OpenCode text model works. The OpenCode SDK
  provider is not used, as it wraps a whole opencode server & does not suit `ToolLoopAgent`.
- TypeSafe AI's Jev decision model is available as an optional `decide` tool (`--decision-model`), off by default. It
  can't call tools or read the repo, so it is only a second opinion on evidence the agent hands it.
- In the workflow the step is `continue-on-error`, & runs in dry run until its verdicts are trusted.

### Consequences

- Good, because a bad model answer can at worst leave noise, never close a real issue, as the model has no write access.
- Good, because the model is a flag, so a cheaper or better OpenCode model is a one word change.
- Bad, because the judgement is only as good as a small model, & is not deterministic, so threads may be closed late or
  not at all.
- Bad, because AI SDK 7's decision API is experimental & may change in patch releases.

## More Information

Brief: [docs/prompts/codex-resolve.md](../prompts/codex-resolve.md). Related: the Claude review job resolves its own
threads in the same workflow.
