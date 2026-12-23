# Proposal

## Why

A queued doup dependency pull request often starts to conflict with `master` once the pull request ahead of it merges,
as many of them change the same files (eg: `go.mod`, `go.sum`, `bun.lock`). The queue then only says `conflicts with
master, rebase`, & the pull request waits for the next scheduled `doup update`, up to a day later. Even then the rebuild
is a push, which turns its auto-merge off, so a maintainer has to queue it again by hand. `doup rebase <PR_URL>` (added
by [#108](https://github.com/brad-jones/doup-openspec/pull/108)) can rebuild one doup pull request on the latest
`master` within minutes, & nothing calls it yet.

## What Changes

- **The queue has doup rebuild its conflicting pull requests.** When a tick finds a queued pull request from a `doup/`
  branch of this repository, opened by the `brad-jones[bot]` App, that conflicts with `master`, it starts a GitHub
  Actions run that runs doup's GitHub Action with `args: rebase <PR_URL>` for it. One run rebuilds every such pull
  request a tick finds, each in its own job. Other conflicting pull requests are left to their authors, as now.
- **The rebuild shares the dependency updates' concurrency group.** It is a second job of `update.yaml`, chosen by a new
  `pull-requests` dispatch input, so a rebuild & the scheduled `doup update` never run at once. The queue only starts a
  rebuild when no update run is running or waiting, as GitHub would otherwise cancel a waiting run when the next one
  queues.
- **At most one rebuild per pull request, head & `master`.** The queue records each request on its noticeboard, so a
  rebuild that fails or changes nothing isn't asked for again until the pull request or `master` moves. While a rebuild
  is due or running, the pull request's `queue` status says `conflicts with master, doup is rebuilding it`. Once it has
  ended without fixing the conflict, the status goes back to `conflicts with master, rebase`.
- **doup's own pushes keep a doup pull request queued.** A push by the App to a pull request from a `doup/` branch of
  this repository that the App opened leaves its auto-merge on. Its queue test, if running, is still cancelled, & the
  new head still needs its checks, an approval & a queue test before it merges. That approval is the `approve` job's,
  given once the AI reviewers are happy, so a rebuilt doup pull request can merge with no person seeing its new head.
  This covers the scheduled `doup update`'s rebuilds too. A push by anyone else, to any pull request, still turns
  auto-merge off.
- **Statuses & labels follow.** A conflicting doup pull request being rebuilt loses the `will-merge` label like any
  conflicting pull request, & regains it once its new head qualifies, without being queued again.
- **A new ADR** records letting doup rebuild its own queued pull requests & exempting its pushes from unqueueing, which
  narrows ADR-0057's "a push turns auto-merge off" rule.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ci/merge-queue`: a push by doup to its own pull request no longer unqueues it, & a queued doup pull request that
  conflicts with `master` is rebuilt by doup without anyone acting.

## Impact

- `scripts/merge-queue.ts` (& its tests): reads each pull request's author & whether a dependency update run is going,
  decides & dispatches the rebuilds, records them in the noticeboard's state, words the status of a pull request being
  rebuilt, & lets `unqueue` keep doup's pushes queued.
- `.github/workflows/update.yaml`: a `pull-requests` input & a `rebase` job, running doup's action once per pull
  request.
- `.github/workflows/merge-queue-events.yaml` & `taskfiles/queue.yaml`: `unqueue` is told who pushed.
- `docs/merge-queue.md`, `docs/releasing.md`'s note on bumping the action, a new ADR, & a pointer to it in ADR-0057.
- No new secrets or App permissions. The tick already has `actions: write`, which dispatching a run needs, & the
  `rebase` job asks the App for the same token as the `update` job.

## Assumptions

- **#108 ships in v0.2.0.** `doup rebase` isn't released yet, & `update.yaml` pins doup's action to v0.1.7. #108 is a
  `feat`, so the first release with it is v0.2.0 (a `feat` bumps the minor). The `rebase` job keeps the same action pin
  as the `update` job & runs doup 0.2.0 through the action's `version` input. Until v0.2.0 is published, a rebuild fails
  at the download, & the pull request's status goes back to `conflicts with master, rebase`, which is today's behaviour.
  The `version` input is dropped when the action is next bumped to v0.2.0 or later, which is done as soon as v0.2.0 is
  published, so the two jobs don't run different doup versions for long.
- **#108 merged before this change.** It brought ADR-0061 (which this change's design & ADR-0062 link to) & the `doup
  rebase` specs. ADR-0062 is numbered after #108's ADR-0061.
- **Only queued doup pull requests are rebuilt by the queue.** Unqueued ones are rebuilt by the scheduled update, as
  now. The queue's job is getting queued pull requests merged.
- **A rebuilt doup pull request may merge unseen.** A maintainer who queues a doup pull request accepts doup's later
  rebuilds of it, which may carry a newer version of the same dependency on the same track. The checks, the AI
  reviewers' approval & the queue's test still gate it. A maintainer who wants to see it first can turn its auto-merge
  off (ADR-0062).
- **`remove-waiting-ci-jobs` has landed & is archived**, so this change's deltas start from the main specs as it left
  them, & ADR-0060 is accepted.
