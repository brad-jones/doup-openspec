# Proposal

## Why

Two CI jobs hold a runner for as long as a pull request's run lasts, only to wait for other jobs: `pr-gate`
(`pr-gate.yaml`, sloth) waits for every check run on the head, & `pr-checks.yaml`'s `conflict-watch` waits for every
other job of its run. The repository runs at most 20 jobs at once. On 2026-12-23 an update run rebased about a dozen
dependency pull requests together. The 20 slots then filled with 9 `pr-gate` & 11 `conflict-watch` jobs, & every job
they were waiting for (the checks, the reviews, the merge queue's own ticks & the queue's event jobs) stayed queued
behind them. The waiters could only end by timing out (60 & 150 minutes), & `pr-gate` would then fail, so the PRs
couldn't merge without being re-run.

Since the merge queue (ADR-0057) landed, neither job is needed. The merge queue already gates every merge, tests each
pull request on the latest `master`, & runs a tick whenever something changes. Waiting can happen in those ticks, which
take a runner for a few seconds, instead of in jobs that hold one for an hour.

## What Changes

- **`pr-gate` is removed.** The ruleset already requires only `queue` (changed by hand on 2026-12-23). The queue counts
  a pull request's checks as passed when its "Pull Request Checks" runs on the head have finished & the one that
  finished last succeeded, which it reads in each tick instead of `pr-gate`'s check run. A PR's `queue` status says
  `waiting for checks` or `waiting: checks <outcome>` (eg: `waiting: checks failed`) instead of naming `pr-gate`.
- **The queue wakes when a pull request's checks finish.** `merge-queue-events.yaml` dispatches a tick when "Pull
  Request Checks" completes, which is when `approve` may have just approved the PR. Until now it woke when "Pull Request
  Gate" completed.
- **`conflict-watch` is removed.** A conflict can only appear in a running pull request's checks when `master` moves, &
  every push to `master` runs a queue tick. That tick now cancels the checks still running for any open pull request
  that conflicts with the new `master`. The gate at the start of `review` & the check before `approve` approves stay as
  they are.
- **A conflicting pull request says so in its `queue` status**, whether it is queued or not: `conflicts with master,
  rebase`. That status is the reason a run cancelled by the queue gives, since a cancelled run carries no message of its
  own.
- **The `watch-pr` skill** stops looking for `conflict-watch`. When a run was cancelled, or no checks ran, it reads the
  PR's `queue` status & GitHub's `mergeable`, & rebases on a conflict as before.
- **A new ADR** records the rule behind this: no CI job holds a runner only to wait for this repository's own jobs or
  checks to finish. A short, bounded wait for an outside reviewer (as `approve` does for Copilot & Codex) is allowed. It
  updates what ADR-0057 says the ruleset requires.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ci/pull-request-checks`: the whole-run conflict watch is replaced by stopping a run when `master` moves & the PR now
  conflicts, & a new requirement that no part of a run holds a slot only to wait for the repository's own jobs or
  checks.
- `ci/merge-queue`: a PR's checks count as passed when its pull request runs on its head finished & passed, the queue
  wakes when a run finishes, & a conflicting PR's status says so whether or not it is queued.
- `agent-skills/watch-pr`: how the skill recognises a conflict once the run no longer has a conflict watch.

## Impact

- `.github/workflows/pr-gate.yaml`: deleted.
- `.github/workflows/pr-checks.yaml`: the `conflict-watch` job & its header comment go. `review` & `approve` keep their
  conflict checks.
- `.github/workflows/merge-queue-events.yaml`: `workflow_run` on "Pull Request Checks" instead of "Pull Request Gate".
- `.github/workflows/merge-queue.yaml`: comments about `pr-gate`. `plan` keeps `actions: write`, which it now also uses
  to cancel runs.
- `scripts/merge-queue.ts` (& its tests): reads each head's "Pull Request Checks" runs (with the run's own token)
  instead of `pr-gate`'s check run, settles `mergeable` for PRs whose checks are running, cancels those that conflict, &
  reports a conflict ahead of auto-merge in a PR's status.
- `scripts/pr-mergeable.ts` (& its tests) & `taskfiles/review.yaml`: the `watch` poller & `review:conflict-watch` go.
  `settle`, `readMergeable` & `review:conflict-gate` stay.
- The `Default` ruleset on `master`: already requires only `queue`, so nothing to change, only to check.
- `docs/merge-queue.md`, a new ADR, ADR-0057's confirmation, & `.apm/skills/watch-pr/SKILL.md` (with its generated
  copies, via `apm install`).
- No new dependencies, secrets or permissions. The runs are read with the default token, which `plan` & `report` already
  give `actions: write`, so the App's installation permissions don't change.
