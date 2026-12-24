---
status: accepted
date: 2026-12-24
decision-makers: Brad Jones
tags:
  - ci
  - release
  - ai
---

# Draft release notes with communique on OpenCode, in the release PR, falling back to convco's commit list

## Context and Problem Statement

The release PR's notes, & so every GitHub release & `CHANGELOG.md` entry, were `convco changelog` output: one bullet per
commit, grouped by commit type
([ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)).
That is the git log with headings, & the few changes users care about are lost among dependency bumps, CI changes &
OpenSpec bookkeeping. Notes written for users need someone (or something) to read the changes & editorialise them. Issue
#42 asks for a model to write a first draft, which a human reviews in the release PR before it is published. What writes
the draft, with which model provider, where does it appear, & what happens when it can't be written?

## Decision Drivers

- A release must never be blocked by the draft: the release PR must still be refreshed with new artifacts when the model
  is unavailable.
- A human reviews the notes before publishing, & can see what was left out.
- The model is set in one place & is easy to change.
- No new secret: `OPENCODE_API_KEY` is already used by
  [ADR-0050](0050-resolve-codex-review-threads-with-a-read-only-ai-sdk-agent-on-opencode.md).
- As little of our own prompt & tooling to maintain as possible.
- convco stays for commit message linting & the next version.

## Considered Options

- communique, installed by pixi, on OpenCode through its OpenAI compatible provider, drafting in the release PR
- A Bun script of our own using the AI SDK on OpenCode, as `codex-resolve` is
- A Claude Code Action step
- communique with `ANTHROPIC_API_KEY`, or with GitHub Models
- communique after tagging, rewriting the published GitHub release (as jdx's repos do)

## Decision Outcome

We chose "communique, installed by pixi, on OpenCode through its OpenAI compatible provider, drafting in the release
PR", because it already does the hard parts (read only tools over the repo & GitHub, a coverage report, link checks & a
draft mode that never publishes), runs on the key we have, & keeps the human review the release PR already gives.

- **The tool.** [communique](https://github.com/jdx/communique), from the `brads-forge` conda channel, pinned by
  `pixi.lock`. `release-prepare` runs `communique generate HEAD --draft ... --review-report ...`, which drafts the
  unreleased changes since the last `v*` tag without publishing anything. One run gives the PR body's notes, the
  `CHANGELOG.md` entry & the coverage report.
- **The provider & model.** `communique.toml` at the repo root sets `provider = "openai"`, OpenCode's
  `https://opencode.ai/inference/openai/v1` & the model, so every model, a `claude-*` one too, goes through OpenCode.
  `OPENCODE_API_KEY` is passed to communique as `OPENAI_API_KEY`. The model is that one line, overridable per run.
  communique reads GitHub with a read only token, the job's own, never the App token that pushes the release PR.
- **The prompt.** `communique.toml`'s `context` & `system_extra` say who the notes are for, point the model at the
  OpenSpec changes each commit archives as the best source of intent, & set the style: users first, Keep a Changelog
  categories, internal changes left out. The notes may add a summary, highlights, a `Breaking Changes` section (which
  every breaking change gets) & `New Contributors`; the `CHANGELOG.md` entry uses only the Keep a Changelog categories.
- **Where.** The draft starts the release PR's description, as convco's notes did, followed by the collapsed coverage
  report, which is stripped like the artifacts table before the notes are published. `CHANGELOG.md` gets the release's
  entry inserted above the earlier ones instead of being regenerated from the whole history. The release job still
  publishes the merged PR's notes, so a human's edits are what ships.
- **The fallback.** When drafting fails for any reason, including a timeout, `release-prepare` uses convco's notes &
  entry as before, says in the PR that the draft failed & why, & succeeds.
- **convco** still lints commit messages & works out the next version, & its changelog is only the fallback.

We rejected "A Bun script of our own", because we'd have to build & maintain the repo tools, coverage tracking, link
checks & prompt communique already has.

We rejected "A Claude Code Action step", because it needs another secret, has no draft or coverage output, & its output
is harder to keep to a fixed shape.

We rejected "`ANTHROPIC_API_KEY` or GitHub Models", because each is another credential & bill to manage, when OpenCode
already serves every model we'd want.

We rejected "communique after tagging", because the notes would then be published unreviewed, & the release PR is
already the review step
([ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)).

### Consequences

- Good, because the notes describe what users get, grouped by impact, & a reviewer sees in the coverage report what each
  commit became.
- Good, because the model is one line of `communique.toml`, & the same draft can be made locally with `task
  release:notes`.
- Good, because a provider outage or a missing key only gives today's notes, with a warning, never a blocked release.
- Bad, because the notes are drafted on every refresh of the release PR (every passing push to master with something to
  release), which costs minutes & tokens each time, & replaces hand edits made before the refresh.
- Bad, because the draft is only as good as the model, & isn't deterministic: it can misdescribe or drop a change, so it
  must be reviewed.
- Bad, because `CHANGELOG.md` now mixes convco's earlier entries with drafted ones, until the earlier ones age out of
  interest.

### Confirmation

`scripts/release-notes.ts`, `scripts/release-prepare.ts` & their tests implement it: the tests cover reading the draft,
the changelog entry, the PR body's sections, stripping them & the fallback. The release PR itself shows whether the
draft was written (its coverage report) or fell back (its warning).

## More Information

Accepted as part of the `draft-release-notes-with-an-llm` OpenSpec change, which plans it; it takes effect when that
change's pull request merges. It refines one detail of
[ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md):
the release PR no longer commits a `CHANGELOG.md` regenerated from the whole history, but master's with the release's
entry inserted. The rest of ADR-0035 stands. Prior art: jdx's mise, pitchfork & mr-boxington repos generate their
release notes with communique after tagging (issue #42 describes how).

[ADR-0067](0067-use-the-release-notes-as-the-releases-changelog-entry.md) refines one detail of this ADR: the
`CHANGELOG.md` entry is the release notes themselves, not a shorter text of only the Keep a Changelog categories.
