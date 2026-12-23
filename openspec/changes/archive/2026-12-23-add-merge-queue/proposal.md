# Proposal

## Why

Several pull requests, from people, Copilot & other agents, can all pass CI against the same `master`. Once one merges
the rest are stale. Today the ruleset's "require branches to be up to date" rule makes someone update each of them,
which is a push: it dismisses the approval & re-runs every paid AI review, for every open PR, on every merge. GitHub's
own merge queue isn't available to personal-account repos, & we don't want a third-party service. We want a queue that
tests each PR on the latest `master` before it merges, without anyone pushing to its branch
([#88](https://github.com/brad-jones/doup-openspec/issues/88)).

## What Changes

- **An Actions-native merge queue.** A maintainer enabling GitHub auto-merge on a PR is what puts it in the queue (no
  label). Only PRs whose auto-merge was enabled by an allowed login (configurable, `brad-jones` for now) are queued. PRs
  from forks are refused.
- The queue takes one eligible PR at a time, lowest number first, & runs the **full** checks (`ci/rebased-checks`) on it
  rebased onto the current `master`. It never pushes to the PR's branch & never merges anything itself.
- It reports a `queue` commit status on the PR's head, posted by the `brad-jones[bot]` GitHub App. `queue` becomes a
  required check, so GitHub's ordinary auto-merge merges a PR once the queue has passed it.
- The ruleset's "require branches to be up to date" rule is turned off. Being tested on the latest `master` by the queue
  replaces it.
- A result stops counting when anything it was based on changes: a push to the PR, auto-merge turned off, or `master`
  moving before the PR merged.
- A push to a queued PR turns its auto-merge off, so it needs a maintainer to queue it again. A PR that fails in the
  queue has its auto-merge turned off too, & the queue moves on to the next.
- Every open PR's `queue` status says where it stands (eg: `2nd in the queue, behind #41`, `waiting for approval`,
  `auto-merge not enabled`).
- A pinned **noticeboard issue** shows the queue & holds its state.
- **Two tiers of CI.** A PR push runs only the fast tier (lint, unit & integration tests), so authors & agents get
  feedback in minutes. The end to end matrix runs in the queue, before merge.
- The release PR doesn't queue. It passes the queue whenever it is built from the current `master`.
- The `watch-pr` skill ignores the `queue` check while waiting on CI, never enables auto-merge, & can optionally keep
  watching a queued PR until it merges or fails in the queue.
- The queue is built to test several PRs at once later (a batch, with bisection to find the culprit) but starts with
  one. The docs describe how batching would work.

## Capabilities

### New Capabilities

- `ci/merge-queue`: how a pull request enters, waits in, is tested by & leaves the merge queue, how results are
  invalidated, what each PR's queue status says, & how the queue is shown on its noticeboard.

### Modified Capabilities

- `ci/rebased-checks` (from `add-rebased-checks-workflow`): a pull request push runs the fast tier rather than the full
  one, & the merge queue runs the full tier.
- `agent-skills/watch-pr` (from `skip-ai-review-on-merge-conflicts`): the skill doesn't wait on the queue, doesn't
  enable auto-merge, & can watch a queued PR through the queue.

## Impact

- New workflows `.github/workflows/merge-queue.yaml` (the queue) & `.github/workflows/merge-queue-events.yaml` (turns a
  queued PR's auto-merge off on push & wakes the queue up on PR events).
- New `scripts/merge-queue.ts` (Bun/TypeScript, Crust, with tests), `taskfiles/queue.yaml` & a
  `.github/merge-queue.yaml` config file.
- `.github/workflows/pr-checks.yaml` calls `checks.yaml` in the fast tier. `checks.yaml` reports the tested tree.
- The `Default` ruleset: strict status checks off, `queue` required from the `brad-jones[bot]` App. Done by hand &
  documented.
- The `brad-jones[bot]` App needs `statuses: write`, `pull-requests: write` & `issues: write`.
- `.apm/skills/watch-pr/SKILL.md`, new `docs/merge-queue.md` (linked from the README), ADR-0032's confirmation text, &
  two new ADRs.
- Depends on `skip-ai-review-on-merge-conflicts` & `add-rebased-checks-workflow`, which must be archived first.
