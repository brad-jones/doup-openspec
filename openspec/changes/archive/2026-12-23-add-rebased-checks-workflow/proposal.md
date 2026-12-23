# Proposal

## Why

The merge queue ([#88](https://github.com/brad-jones/doup-openspec/issues/88), change `add-merge-queue`) has to run the
same checks & tests a pull request gets, against the PR **rebased onto the latest `master`**, without pushing anything
to the PR's branch & without a second copy of the gates. Today those jobs live inside
`.github/workflows/pr-checks.yaml`, tied to the `pull_request` event: they test GitHub's merge commit, their commit
range comes from the event payload, & they sit beside the `review` & `approve` jobs, which must never run in the queue.
So nothing else can reuse them.

## What Changes

- The `checks` job & the `test` matrix move out of `pr-checks.yaml` into one reusable workflow that tests a PR given its
  head commit & a base commit. It rebases the head onto the base inside the runner & tests the result. Nothing is
  pushed.
- The reusable workflow has two tiers: **fast** (lint, unit & integration tests) & **full** (fast plus the end to end
  matrix on every platform). The merge queue change will use the tiers to keep only the fast one on every push.
- A docs-only PR (by `skip-tests-for-docs-only-prs`'s rule) is only given the docs lint, whatever tier was asked for.
  The reusable workflow works this out itself from the head & base, so PR runs, on-demand runs & the merge queue all get
  it.
- `pr-checks.yaml` calls it with the PR's head & base, in the full tier, so what a PR is checked for doesn't change. Its
  `review`, `approve` & (from `skip-ai-review-on-merge-conflicts`) `conflict-watch` jobs stay where they are.
- A maintainer can run the full tier for any PR on demand, rebased onto the base branch as it is now, from the Actions
  tab. This is the primitive the queue builds on, & a way to try the slow tests before queueing a risky PR.
- PRs from forks are refused by the on-demand run, as the end to end tests need secrets.

## Capabilities

### New Capabilities

- `ci/rebased-checks`: testing a pull request as its commits rebased onto a chosen base commit, in a fast or a full
  tier, on every pull request push & on demand.

### Modified Capabilities

None. The pull request checks keep their requirements: a PR is still linted, unit, integration & end to end tested on
every push.

## Impact

- New `.github/workflows/checks.yaml` (reusable, `workflow_call` & `workflow_dispatch`).
- `.github/workflows/pr-checks.yaml` loses its `checks` & `test` jobs to one job calling the reusable workflow; `review`
  needs it instead.
- A small composite action or script for "check out head, rebase onto base", shared by the jobs that run PR code.
- Check run names on PRs change (eg: `ci / checks`, `ci / Test linux-amd64`). `pr-gate` waits for all of them, so
  nothing to update there.
- An ADR recording that PR checks run on the PR rebased inside the runner, through one shared workflow.
- `scripts/pr-scope.ts` (from `skip-tests-for-docs-only-prs`) gains a git mode, & `pr-checks.yaml`'s `needs-to-run`
  stops working out the scope, as `checks.yaml` does it.
- Lands after `skip-tests-for-docs-only-prs`. `add-merge-queue` depends on this change.
