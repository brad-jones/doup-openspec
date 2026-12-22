# Proposal

## Why

Every pull request run of `.github/workflows/pr-checks.yaml` ends with three paid AI reviews (Copilot, Codex & a Claude
Opus review). GitHub never starts a `pull_request` run for a PR that already conflicts with its base, so the wasted
reviews come from PRs that were mergeable when pushed & became conflicted while their run was going, because `master`
moved. They can't merge as they stand, & resolving the conflict changes the diff, so the review is thrown away
([#86](https://github.com/brad-jones/doup-openspec/issues/86)).

## What Changes

- A new deterministic (no AI) conflict watch runs for the whole of every pull request run, from its start until every
  other job has finished. It keeps asking GitHub whether the PR can merge, because a "mergeable" answer is only true
  until `master` moves again.
- When GitHub says the PR conflicts, at any point in the run, the watch fails with a clear "conflicts with the base
  branch, rebase it" reason & cancels the rest of the run, so no further checks, tests or reviews are spent on code that
  can't merge as it is, & the PR is never approved.
- AI reviews start only once the checks & tests have passed **and** GitHub gives a settled "mergeable" answer at that
  moment. A check at the start of the `review` job waits for that answer rather than acting on GitHub's lazily computed
  `UNKNOWN`, & fails as "undetermined" if GitHub can't settle it within a generous limit.
- The `approve` job checks once more just before approving, & refuses a PR that conflicts by then.
- The `watch-pr` skill learns what a conflict looks like (a failed conflict watch or review check, an `approve` that
  ends `conflicting`, or no checks at all on a conflicted PR) & rebases onto the base branch instead of stopping or
  "fixing" the code.

## Capabilities

### New Capabilities

- `ci/pull-request-checks`: what every pull request run checks & in what order, starting with the conflict watch that
  guards the run & the mergeable check that gates the paid AI reviews.
- `agent-skills/watch-pr`: how the `watch-pr` agent skill shepherds a PR through CI & review, starting with how it
  reacts to a PR that conflicts with its base.

### Modified Capabilities

None.

## Impact

- `.github/workflows/pr-checks.yaml`: a new `conflict-watch` job that lasts the whole run; `review` gains a mergeable
  check & a cancel step before it requests any review (it doesn't `need` the watch, which outlasts it).
- A new script in `scripts/` (Bun/TypeScript, Crust, with tests) & `review:conflict-*` tasks in `taskfiles/review.yaml`.
  Its "is this PR mergeable" read is exported for the later merge queue change to reuse.
- `scripts/auto-approve.ts` refuses to approve a PR that conflicts with its base.
- `.apm/skills/watch-pr/SKILL.md` (& its generated copies, via `apm install`).
- No new dependencies or secrets. The watch job & `review` need `actions: write` to cancel the run.
