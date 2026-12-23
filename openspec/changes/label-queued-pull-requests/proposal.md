# Proposal

## Why

You can't see from a list of pull requests which ones the merge queue will merge. Being queued is GitHub's auto-merge,
enabled by an allowed login, which the PR list doesn't show, & the `queue` status only shows on each PR's own checks. A
label makes it visible at a glance, in the PR list, on GitHub's mobile app & in `gh pr list`: a labelled PR is going to
merge without anyone doing anything more, as long as its tests pass, & an unlabelled one needs attention or isn't
queued.

## What Changes

- The merge queue puts a `will-merge` label on every queued pull request (open, into `master`, with auto-merge enabled
  by an allowed login) that is on its way to merging by itself: being tested, passed, waiting its turn, or waiting only
  for its checks to finish or for GitHub to settle whether it conflicts.
- A queued pull request that needs someone to act doesn't carry the label: a draft, one waiting for approval, one with
  unresolved review threads, one that conflicts with `master`, & one whose checks finished without passing.
- The queue removes the label whenever a pull request stops qualifying, for any reason: auto-merge turned off by hand, a
  push, a failure in the queue, a release timeout, a conflict, a new review thread, the pull request merging, or it
  being closed.
- The label is cosmetic & output only. Adding it by hand doesn't queue a pull request, & removing it doesn't unqueue
  one. The queue puts it back where it belongs, & takes it off where it doesn't.
- The release pull request & pull requests from forks never carry the label, as the queue never tests them.
- The label follows every pull request event the queue already reacts to (auto-merge enabled or disabled, a draft marked
  ready or converted, a pull request closed, its checks finishing) within about a minute, without waiting behind a test
  that is running. Changes no event announces, eg: a person approving or resolving a thread, show at the queue's next
  tick.
- A failure to set or clear the label never stops the queue, & never changes a `queue` status.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ci/merge-queue`: new requirements, that queued pull requests on their way to merging carry a label that the queue
  adds & removes.

## Impact

- `scripts/merge-queue.ts`: works out which pull requests should carry the label, adds & removes it in every tick, &
  gets a `labels` subcommand that does only that. Unit tests in `scripts/merge-queue.test.ts`.
- `.github/workflows/merge-queue-events.yaml`: a new job that updates the labels on every event that wakes the queue. No
  new trigger, so the "Merge queue events" Actions policy is unchanged.
- `taskfiles/queue.yaml`: a `queue:labels` task.
- `docs/merge-queue.md`: documents the label.
- The repository gets a new `will-merge` label, created by the queue the first time it needs it.

## Assumptions

- The label means "this PR is going to merge without any further intervention, assuming all its tests pass", as the
  maintainer defined it. So a queued pull request that needs someone to act is left unlabelled. The maintainer named
  conflicts, drafts, waiting for approval & unresolved threads.
- Checks that finished without passing (failed, cancelled, timed out, failed to start or waiting for approval to run)
  also leave a pull request unlabelled, by the same rule: someone has to re-run them or push a fix. That includes a run
  that `pr-checks.yaml` cancelled because GitHub couldn't settle whether the pull request can merge. The maintainer
  confirmed this.
- Checks still running, & GitHub not yet having settled whether a pull request conflicts, need nobody, so those pull
  requests keep the label.
- The release pull request isn't part of the queue, even with auto-merge enabled, because the queue never tests it & the
  noticeboard doesn't list it.
- The label is named `will-merge`, the maintainer's choice. Not `queued`: in the queue's docs & code "queued" means any
  pull request with auto-merge enabled by an allowed login, & many of those don't carry the label. Not the noticeboard's
  `merge-queue` label, which means "the noticeboard issue".
