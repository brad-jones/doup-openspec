# Proposal

## Why

You can't see from a list of pull requests which ones are in the merge queue. Being queued is GitHub's auto-merge,
enabled by an allowed login, which the PR list doesn't show, & the `queue` status only shows on each PR's own checks. A
label on every queued pull request makes the queue visible at a glance, in the PR list, on GitHub's mobile app & in `gh
pr list`.

## What Changes

- The merge queue puts a `queued` label on every pull request in the queue: open, into `master`, with auto-merge enabled
  by an allowed login. That includes queued pull requests still waiting for something (approval, checks, a draft, a
  conflict).
- The queue removes the label whenever a pull request leaves the queue, for any reason: auto-merge turned off by hand, a
  push, a failure in the queue, a release timeout, the pull request merging, or it being closed.
- The label is cosmetic & output only. Adding it by hand doesn't queue a pull request, & removing it doesn't unqueue
  one. The queue puts it back where it belongs, & takes it off where it doesn't.
- The release pull request & pull requests from forks never carry the label, as the queue never tests them.
- The label appears or goes within about a minute of auto-merge being enabled or disabled, or the pull request merging
  or closing, & doesn't wait behind a test that is running.
- A failure to set or clear the label never stops the queue, & never changes a `queue` status.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ci/merge-queue`: a new requirement, that queued pull requests carry a label that the queue adds & removes.

## Impact

- `scripts/merge-queue.ts`: works out which pull requests should carry the label, adds & removes it in every tick, &
  gets a `label` subcommand for one pull request. Unit tests in `scripts/merge-queue.test.ts`.
- `.github/workflows/merge-queue-events.yaml`: a new job that labels or unlabels the pull request an event is about. No
  new trigger, so the "Merge queue events" Actions policy is unchanged.
- `taskfiles/queue.yaml`: a `queue:label` task.
- `docs/merge-queue.md`: documents the label.
- The repository gets a new `queued` label, created by the queue the first time it needs it.

## Assumptions

- "In the queue" means what the queue already means by queued: auto-merge enabled by a login in `allowed-enablers`. A
  queued pull request that isn't ready yet is still in the queue, & is labelled.
- The release pull request isn't part of the queue, even with auto-merge enabled, because the queue never tests it & the
  noticeboard doesn't list it.
- The label is named `queued`. The noticeboard's `merge-queue` label already means "the noticeboard issue", so it isn't
  reused.
