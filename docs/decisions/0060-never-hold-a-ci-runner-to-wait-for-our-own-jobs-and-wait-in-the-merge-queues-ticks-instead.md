---
status: accepted
date: 2026-12-23
decision-makers: Brad Jones
tags:
  - ci
  - automation
  - github
---

# Never hold a CI runner to wait for our own jobs, & wait in the merge queue's ticks instead

## Context and Problem Statement

The repository runs at most 20 GitHub Actions jobs at once, shared by every workflow. Two jobs held one of those slots
for as long as a pull request's run lasted, only to wait for other jobs: `pr-gate` (sloth, polling every check run on
the head, the one required PR check) & `pr-checks.yaml`'s `conflict-watch` (polling `mergeable` until every other job of
its run had finished). On 2026-12-23 a dependency update run rebased about a dozen pull requests at once. All 20 slots
filled with 9 `pr-gate` & 11 `conflict-watch` jobs, & the checks, reviews & merge queue jobs they were waiting for
stayed queued behind them until the waiters timed out, an hour or more later. How should CI wait for its own jobs to
finish, without starving them?

## Decision Drivers

- A burst of pull requests (dependency updates, agents) must slow CI down, not stop it.
- The merge queue
  ([ADR-0057](0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md))
  already gates every merge, & already runs a tick on every push to `master`, on PR events & every 15 minutes.
- The default token's API allowance is shared too, & pollers spend it for the whole of every run.

## Considered Options

- No job holds a runner to wait for the repository's own jobs or checks: the merge queue's ticks read the outcome of a
  PR's checks, & act on `master` moving, when they run
- Keep the waiting jobs, & cap how many pull request runs go at once
- Keep the waiting jobs, & make them as short-lived as possible

## Decision Outcome

Chosen option: "No job holds a runner to wait for the repository's own jobs or checks", because it removes the cause: a
waiting job's slot is a slot the jobs it waits for can't have, however many runs are allowed at once. The queue's ticks
already look at every open pull request, take a runner for seconds, & collapse a burst of events into one or two.

Its shape:

- A job may only `need` other jobs of its own run, which GitHub starts when they are done. It never polls for this
  repository's jobs, runs or checks to finish.
- The queue counts a pull request's checks as passed when its pull request runs on its head have finished & the one that
  finished last succeeded, read in each tick, & is woken when such a run finishes. The ruleset requires only the App's
  `queue` status.
- A job may wait for an outside reviewer (eg: `approve` waiting for Copilot & Codex to post their reviews), as long as
  the wait has a short limit & gives up on a reviewer that never comes. Those reviewers aren't part of this repository's
  CI, & the wait ends on its own, so it slows a burst down but can't stall it. Copilot's review does run as a dynamic
  Actions run in this repository; whether it shares the job limit is unconfirmed, but if it does, the waiting `approve`
  jobs still free their slots within their limit. Moving that wait out of a job would mean redesigning how pull requests
  are approved.
- A conflict that appears while a pull request's run is going is acted on by the tick that runs when `master` moves,
  which cancels that run. Checks made at one moment inside a job (eg: before asking the AI reviewers) are fine, as long
  as their wait is short & bounded.

We rejected "cap how many runs go at once", because with any cap the waiters still take up two of every cap's slots, &
the cap holds back the work too.

We rejected "make them short-lived", because a job that waits for others to finish holds its slot for exactly as long as
they take, & a gate must wait for all of them to mean anything.

### Consequences

- Good, because no number of pull requests at once can stall CI: every job holding a runner is doing work, or waiting a
  bounded time for an outside reviewer.
- Good, because the polling of `pr-gate` & `conflict-watch` (several hundred API requests an hour per run) goes.
- Neutral, because the queue becomes the one place that decides whether a pull request's checks are good enough to
  merge.
- Bad, because a conflict that appears during a queue test is only acted on once that test ends, as ticks never overlap.
- Bad, because in a burst, many `approve` jobs can each hold a slot for up to their limit (15 minutes) while they wait
  for the AI reviewers.
- Bad, because there is no single "all checks passed" check on a pull request any more, only GitHub's checks summary &
  the `queue` status.

### Confirmation

No workflow in `.github/workflows/` has a job that polls for this repository's jobs, runs or check runs to finish (there
is no `pr-gate.yaml`, & `pr-checks.yaml` has no `conflict-watch`). The only waits for outside reviewers are bounded
(`approve`'s `max-wait`). The `Default` ruleset requires only `queue`. `scripts/merge-queue.test.ts` covers reading a
pull request's checks from its runs & cancelling the runs of a pull request that conflicts. Accepted on 2026-12-23,
after a burst of pull request runs larger than the job limit finished without any job timing out.

## More Information

Proposed by the OpenSpec change `remove-waiting-ci-jobs`. It updates what
[ADR-0057](0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md)'s
confirmation says the ruleset requires (`queue` alone, no longer `pr-gate`), & replaces the whole-run conflict watch
added by the OpenSpec change `skip-ai-review-on-merge-conflicts`.
