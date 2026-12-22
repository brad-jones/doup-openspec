# Proposal

## Why

Every pull request run of `.github/workflows/pr-checks.yaml` ends with three paid AI reviews (Copilot, Codex & a Claude
Opus review). GitHub never starts a `pull_request` run for a PR that already conflicts with its base, so the wasted
reviews come from PRs that were mergeable when pushed & became conflicted while their run was going, because `master`
moved. They can't merge as they stand, & resolving the conflict changes the diff, so the review is thrown away
([#86](https://github.com/brad-jones/doup-openspec/issues/86)).

## What Changes

- A new deterministic (no AI) conflict watch runs alongside the checks & tests of every pull request run. It asks GitHub
  whether the PR can merge until GitHub gives a settled answer, rather than acting on GitHub's lazily computed
  `UNKNOWN`.
- When the PR conflicts, the watch fails with a clear "conflicts with the base branch, rebase it" reason & cancels the
  rest of the run, so no checks, tests or reviews are spent on code that can't merge as it is, & the PR is never
  approved.
- When GitHub can't settle the answer within a generous limit, the watch fails as "undetermined" instead of guessing.
- AI reviews only start once the conflict watch has passed, as well as the checks & tests.
- The `watch-pr` skill learns what a conflict looks like (a failed conflict watch, or no checks at all on a conflicted
  PR) & rebases onto the base branch instead of stopping or "fixing" the code.

## Capabilities

### New Capabilities

- `ci/pull-request-checks`: what every pull request run checks & in what order, starting with the conflict watch that
  gates the paid AI reviews.
- `agent-skills/watch-pr`: how the `watch-pr` agent skill shepherds a PR through CI & review, starting with how it
  reacts to a PR that conflicts with its base.

### Modified Capabilities

None.

## Impact

- `.github/workflows/pr-checks.yaml`: a new `conflict-watch` job, & `review` waits for it.
- A new script in `scripts/` (Bun/TypeScript, Crust, with tests) & a `review:conflict-watch` task in
  `taskfiles/review.yaml`. Its "is this PR mergeable" logic is exported for the later merge queue change to reuse.
- `.apm/skills/watch-pr/SKILL.md` (& its generated copies, via `apm install`).
- No new dependencies or secrets. The run's own token needs `actions: write` in the watch job to cancel the run.
